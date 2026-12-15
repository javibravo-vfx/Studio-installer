"""The installer window."""

import os
import sys
import traceback

try:
    from PySide6 import QtCore, QtGui, QtWidgets
except ImportError:  # pragma: no cover
    from PySide2 import QtCore, QtGui, QtWidgets

from . import VERSION, REPO, apps, local, network, selfupdate, settings

C_BG, C_PANEL, C_BORDER, C_BORDER_HI = "#1C1C1C", "#232323", "#2E2E2E", "#484848"
C_TEXT, C_DIM, C_SEL_BG, C_SEL_TEXT = "#C8C8C8", "#777777", "#303030", "#E8E8E8"
C_BTN, C_BTN_HO = "#2A2A2A", "#353535"
C_ACCENT, C_ACCENT_BG = "#4ec9c9", "#2f7f8f"
C_OK, C_WARN, C_ERR, C_NEW = "#70aa70", "#d4b44a", "#e06060", "#F4C443"

STYLE = """
QWidget {{ background-color: {bg}; color: {text}; font-family: "Segoe UI","Tahoma",sans-serif; font-size: 9pt; }}
QLabel {{ background: transparent; }}
QLabel#dim {{ color: {dim}; }}
QLabel#appname {{ color: {seltext}; font-size: 10pt; font-weight: bold; letter-spacing: 1px; }}
QLabel#title {{ color: {seltext}; font-size: 11pt; font-weight: bold; }}
QLabel#section {{ color: {dim}; font-size: 8pt; font-weight: bold; letter-spacing: 1px; }}
QFrame#topbar {{ background-color: {panel}; border-bottom: 1px solid {border}; }}
QFrame#statusbar {{ background-color: #1A1A1A; border-top: 1px solid {border}; }}
QFrame#banner {{ background-color: #2b2a1f; border-bottom: 1px solid #4a4528; }}
QFrame#sep {{ background-color: {border}; max-height: 1px; min-height: 1px; border: none; }}
QWidget#details {{ background-color: {panel}; }}
QLineEdit {{ background-color: {bg}; border: 1px solid {border}; border-radius: 2px; padding: 3px 6px; }}
QPushButton, QToolButton {{ background-color: {btn}; border: 1px solid {border}; border-radius: 2px;
            padding: 5px 12px; min-height: 16px; }}
QPushButton:hover, QToolButton:hover {{ background-color: {btnho}; border-color: {borderhi}; }}
QPushButton:pressed {{ background-color: #202020; }}
QPushButton#primary {{ background-color: {accentbg}; border-color: {accent}; color: #ffffff; font-weight: bold; }}
QPushButton#primary:hover {{ background-color: #36909f; }}
QPushButton:disabled {{ color: #4a4a4a; border-color: #262626; background-color: #242424; }}
QTreeWidget {{ background-color: {bg}; border: none; outline: none; }}
QTreeWidget::item {{ padding: 7px 4px; border-bottom: 1px solid #242424; }}
QTreeWidget::item:selected {{ background-color: {selbg}; color: {seltext}; }}
QTreeWidget::indicator {{ width: 12px; height: 12px; border: 1px solid {borderhi}; border-radius: 2px; background: {bg}; }}
QTreeWidget::indicator:checked {{ background: {accentbg}; border-color: {accent}; }}
QHeaderView::section {{ background-color: {panel}; color: {dim}; border: none; border-bottom: 1px solid {border};
            padding: 5px 6px; font-size: 8pt; font-weight: bold; }}
QTextBrowser {{ background-color: {bg}; border: 1px solid {border}; border-radius: 2px; padding: 4px; }}
QProgressBar {{ background: {border}; border: none; border-radius: 2px; max-height: 4px; }}
QProgressBar::chunk {{ background: {accent}; border-radius: 2px; }}
QSplitter::handle {{ background-color: {border}; }}
QScrollBar:vertical {{ background: {bg}; width: 12px; margin: 0; border-left: 1px solid {border}; }}
QScrollBar::handle:vertical {{ background: {accentbg}; min-height: 28px; border-radius: 4px; margin: 2px; }}
QScrollBar::handle:vertical:hover, QScrollBar::handle:vertical:pressed {{ background: {accent}; }}
QScrollBar::add-page:vertical, QScrollBar::sub-page:vertical {{ background: transparent; }}
QScrollBar::add-line, QScrollBar::sub-line {{ height: 0; width: 0; }}
QMenu {{ background-color: {panel}; border: 1px solid {border}; }}
QMenu::item {{ padding: 5px 20px 5px 10px; }}
QMenu::item:selected {{ background-color: {selbg}; }}
QToolTip {{ background-color: #2a2a2a; color: {text}; border: 1px solid {border}; padding: 3px 6px; }}
QMessageBox {{ background-color: {panel}; }}
""".format(bg=C_BG, panel=C_PANEL, border=C_BORDER, borderhi=C_BORDER_HI, text=C_TEXT, dim=C_DIM,
           selbg=C_SEL_BG, seltext=C_SEL_TEXT, btn=C_BTN, btnho=C_BTN_HO, accent=C_ACCENT,
           accentbg=C_ACCENT_BG)

LOGO_SVG = (b'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256">'
            b'<g fill="none" stroke-linecap="round" stroke-linejoin="round" stroke-width="15">'
            b'<rect x="8.5" y="48.5" width="239" height="176" rx="18" stroke="#6E6E6E"/>'
            b'<path d="M8.5 98 H247.5" stroke="#6E6E6E"/>'
            b'<path d="M128 122 V186 M100 160 L128 188 L156 160" stroke="#F4C443"/>'
            b'<path d="M84 204 H172" stroke="#BDBDBD"/></g></svg>')

COL_APP, COL_DRIVE, COL_GH, COL_PC = range(4)
STATE_TEXT = {"installed": ("✓", C_OK), "missing": ("—", C_DIM), "other root": ("≠", C_WARN),
              "needs first run": ("…", C_WARN), "unknown": ("?", C_DIM)}


def logo_pixmap(size):
    from PySide6 import QtSvg
    r = QtSvg.QSvgRenderer(QtCore.QByteArray(LOGO_SVG))
    pm = QtGui.QPixmap(size, size)
    pm.fill(QtCore.Qt.transparent)
    p = QtGui.QPainter(pm)
    p.setRenderHint(QtGui.QPainter.Antialiasing)
    r.render(p)
    p.end()
    return pm


# ── background jobs ──────────────────────────────────────────────────────────

class _Signals(QtCore.QObject):
    progress = QtCore.Signal(int, int, str)
    done = QtCore.Signal(object)
    failed = QtCore.Signal(str)


class Job(QtCore.QRunnable):
    def __init__(self, fn, *args):
        super().__init__()
        self.fn, self.args = fn, args
        self.signals = _Signals()

    def run(self):
        try:
            res = self.fn(*self.args, lambda d, t, m="": self.signals.progress.emit(int(d), int(t or 0), m))
        except Exception as exc:  # noqa: BLE001
            traceback.print_exc()
            self.signals.failed.emit(str(exc))
            return
        self.signals.done.emit(res)


def _sep():
    f = QtWidgets.QFrame()
    f.setObjectName("sep")
    return f


def _section(text):
    lbl = QtWidgets.QLabel(text.upper())
    lbl.setObjectName("section")
    return lbl


# ── window ───────────────────────────────────────────────────────────────────

class InstallerWindow(QtWidgets.QWidget):
    def __init__(self, env=None, offline=False):
        super().__init__()
        self.env = env or local.Env()
        self.offline = offline
        self.setWindowTitle("Studio Toolbar Installer")
        self.setWindowIcon(QtGui.QIcon(logo_pixmap(64)))
        self.setStyleSheet(STYLE)
        self.resize(1040, 640)
        self.setMinimumSize(820, 500)
        s = settings.load()
        self.root = s.get("root") or local.DEFAULT_ROOT
        self.remote, self.remote_err, self.self_update = {}, {}, None
        self.targets = {}
        self.busy = False
        self.pool = QtCore.QThreadPool.globalInstance()
        self._jobs = []
        self._build()
        self.refresh_local()
        if not offline:
            QtCore.QTimer.singleShot(150, self.check_github)

    # -- layout ---------------------------------------------------------------

    def _build(self):
        v = QtWidgets.QVBoxLayout(self)
        v.setContentsMargins(0, 0, 0, 0)
        v.setSpacing(0)

        top = QtWidgets.QFrame()
        top.setObjectName("topbar")
        t = QtWidgets.QHBoxLayout(top)
        t.setContentsMargins(12, 8, 12, 8)
        t.setSpacing(8)
        logo = QtWidgets.QLabel()
        logo.setPixmap(logo_pixmap(26))
        t.addWidget(logo)
        name = QtWidgets.QLabel("STUDIO TOOLBAR INSTALLER")
        name.setObjectName("appname")
        t.addWidget(name)
        ver = QtWidgets.QLabel("v" + VERSION)
        ver.setObjectName("dim")
        t.addWidget(ver)
        t.addStretch(1)
        lbl = QtWidgets.QLabel("Studio drive")
        lbl.setObjectName("dim")
        t.addWidget(lbl)
        self.ed_root = QtWidgets.QLineEdit(self.root)
        self.ed_root.setReadOnly(True)
        self.ed_root.setMinimumWidth(260)
        self.ed_root.setToolTip("Where the toolbars live for the whole studio (every PC reads them from here)")
        t.addWidget(self.ed_root)
        b = QtWidgets.QToolButton()
        b.setText("…")
        b.setToolTip("Pick another folder for the toolbars")
        b.clicked.connect(self.on_pick_root)
        t.addWidget(b)
        self.b_check = QtWidgets.QPushButton("Check GitHub")
        self.b_check.setToolTip("Looks for new versions (also done when the window opens)")
        self.b_check.clicked.connect(self.check_github)
        t.addWidget(self.b_check)
        v.addWidget(top)

        self.banner = QtWidgets.QFrame()
        self.banner.setObjectName("banner")
        bl = QtWidgets.QHBoxLayout(self.banner)
        bl.setContentsMargins(12, 6, 12, 6)
        self.lbl_banner = QtWidgets.QLabel()
        bl.addWidget(self.lbl_banner, 1)
        self.b_selfupdate = QtWidgets.QPushButton("Update installer")
        self.b_selfupdate.clicked.connect(self.on_self_update)
        bl.addWidget(self.b_selfupdate)
        self.banner.hide()
        v.addWidget(self.banner)

        split = QtWidgets.QSplitter(QtCore.Qt.Horizontal)
        left = QtWidgets.QWidget()
        lv = QtWidgets.QVBoxLayout(left)
        lv.setContentsMargins(0, 0, 0, 0)
        lv.setSpacing(0)
        self.tree = QtWidgets.QTreeWidget()
        self.tree.setColumnCount(4)
        self.tree.setHeaderLabels(["APP", "ON THE DRIVE", "GITHUB", "THIS PC"])
        self.tree.setRootIsDecorated(False)
        self.tree.setUniformRowHeights(True)
        self.tree.setIndentation(0)
        h = self.tree.header()
        h.setStretchLastSection(True)
        h.setSectionResizeMode(COL_APP, QtWidgets.QHeaderView.Fixed)
        self.tree.setColumnWidth(COL_APP, 190)
        self.tree.setColumnWidth(COL_DRIVE, 110)
        self.tree.setColumnWidth(COL_GH, 120)
        self.items = {}
        for a in apps.APPS:
            it = QtWidgets.QTreeWidgetItem(["  " + a.label, "", "", ""])
            it.setData(0, QtCore.Qt.UserRole, a.key)
            it.setFlags(it.flags() | QtCore.Qt.ItemIsUserCheckable)
            it.setCheckState(0, QtCore.Qt.Unchecked)
            if a.key == "shared":
                it.setToolTip(0, "Code and defaults every toolbar uses (Lookdev presets, charts…).\n"
                                 "Your HDRIs and edited presets are never touched")
            self.tree.addTopLevelItem(it)
            self.items[a.key] = it
        self.tree.currentItemChanged.connect(lambda *_: self._show_details())
        self.tree.itemChanged.connect(lambda *_: self._update_buttons())
        lv.addWidget(self.tree, 1)

        acts = QtWidgets.QHBoxLayout()
        acts.setContentsMargins(10, 10, 10, 10)
        acts.setSpacing(6)
        self.b_update = QtWidgets.QPushButton("Update drive")
        self.b_update.setObjectName("primary")
        self.b_update.setToolTip("Downloads the ticked apps from GitHub and installs them on the studio drive.\n"
                                 "Every PC picks them up the next time the program starts the toolbar")
        self.b_update.clicked.connect(self.on_update_drive)
        self.b_local = QtWidgets.QPushButton("Install on this PC")
        self.b_local.setToolTip("Hooks the ticked toolbars into the programs installed on this PC\n"
                                "(every version found), reading them from the studio drive")
        self.b_local.clicked.connect(self.on_install_local)
        self.b_unlocal = QtWidgets.QPushButton("Uninstall from this PC…")
        self.b_unlocal.setToolTip("Takes the ticked toolbars out of this PC's programs (the drive is not touched)")
        self.b_unlocal.clicked.connect(self.on_uninstall_local)
        self.b_rollback = QtWidgets.QPushButton("Rollback…")
        self.b_rollback.setToolTip("Puts back the version on the drive before the last update (selected app)")
        self.b_rollback.clicked.connect(self.on_rollback)
        self.b_zip = QtWidgets.QPushButton("Install from ZIP…")
        self.b_zip.setToolTip("No internet here? Download the release ZIPs on another machine\n"
                              "(StudioToolbar-max-2.22.0.zip…) and install them from here")
        self.b_zip.clicked.connect(self.on_install_zip)
        for w in (self.b_update, self.b_local, self.b_unlocal, self.b_rollback):
            acts.addWidget(w)
        acts.addStretch(1)
        acts.addWidget(self.b_zip)
        lv.addLayout(acts)
        split.addWidget(left)

        right = QtWidgets.QWidget()
        right.setObjectName("details")
        rv = QtWidgets.QVBoxLayout(right)
        rv.setContentsMargins(16, 14, 16, 14)
        rv.setSpacing(6)
        self.lbl_title = QtWidgets.QLabel()
        self.lbl_title.setObjectName("title")
        rv.addWidget(self.lbl_title)
        self.lbl_info = QtWidgets.QLabel()
        self.lbl_info.setObjectName("dim")
        self.lbl_info.setWordWrap(True)
        self.lbl_info.setOpenExternalLinks(True)
        self.lbl_info.setTextFormat(QtCore.Qt.RichText)
        rv.addWidget(self.lbl_info)
        rv.addSpacing(6)
        rv.addWidget(_section("This PC"))
        self.lbl_pc = QtWidgets.QLabel()
        self.lbl_pc.setWordWrap(True)
        self.lbl_pc.setTextFormat(QtCore.Qt.RichText)
        self.lbl_pc.setTextInteractionFlags(QtCore.Qt.TextSelectableByMouse)
        rv.addWidget(self.lbl_pc)
        rv.addSpacing(6)
        rv.addWidget(_section("What's new"))
        self.notes = QtWidgets.QTextBrowser()
        self.notes.setOpenExternalLinks(True)
        rv.addWidget(self.notes, 1)
        split.addWidget(right)
        split.setStretchFactor(0, 3)
        split.setStretchFactor(1, 2)
        split.setSizes([620, 420])
        v.addWidget(split, 1)

        bar = QtWidgets.QFrame()
        bar.setObjectName("statusbar")
        b = QtWidgets.QHBoxLayout(bar)
        b.setContentsMargins(10, 4, 10, 4)
        self.lbl_status = QtWidgets.QLabel()
        b.addWidget(self.lbl_status, 1)
        self.prog = QtWidgets.QProgressBar()
        self.prog.setTextVisible(False)
        self.prog.setFixedWidth(180)
        self.prog.hide()
        b.addWidget(self.prog)
        v.addWidget(bar)
        self.tree.setCurrentItem(self.items["max"])

    # -- status ---------------------------------------------------------------

    def status(self, msg, color=C_TEXT):
        self.lbl_status.setText("<span style='color:%s'>●</span>&nbsp; %s" % (color, msg))

    def _run(self, fn, args, done, label):
        self.busy = True
        self._update_buttons()
        self.status(label)
        self.prog.setRange(0, 0)
        self.prog.show()
        job = Job(fn, *args)
        self._jobs.append(job)

        def prog(d, t, m):
            if t:
                self.prog.setRange(0, t)
                self.prog.setValue(min(d, t))
            if m:
                self.status(m)

        def finish(res=None, err=None):
            self.busy = False
            self.prog.hide()
            if job in self._jobs:
                self._jobs.remove(job)
            if err is not None:
                self.status(err, C_ERR)
            else:
                done(res)
            self._update_buttons()

        job.signals.progress.connect(prog)
        job.signals.done.connect(lambda r: finish(r))
        job.signals.failed.connect(lambda e: finish(err=e))
        self.pool.start(job)

    # -- data -----------------------------------------------------------------

    def checked(self):
        return [k for k, it in self.items.items() if it.checkState(0) == QtCore.Qt.Checked]

    def current(self):
        it = self.tree.currentItem()
        return apps.find(it.data(0, QtCore.Qt.UserRole)) if it else None

    def refresh_local(self):
        ok = os.path.isdir(self.root)
        self.ed_root.setStyleSheet("" if ok else "color: %s;" % C_ERR)
        self.ed_root.setText(self.root)
        try:
            tg = local.targets(self.root, self.env)
        except Exception as exc:  # noqa: BLE001
            tg = []
            self.status("This PC: %s" % exc, C_WARN)
        self.targets = {}
        for t in tg:
            self.targets.setdefault(t.dcc, []).append(t)
        self.tree.blockSignals(True)
        for a in apps.APPS:
            it = self.items[a.key]
            inst = network.installed(self.root, a)
            it.setText(COL_DRIVE, inst["version"] if inst else "—")
            it.setForeground(COL_DRIVE, QtGui.QColor(C_TEXT if inst else C_DIM))
            self._paint_remote(a)
            if a.dcc:
                tl = self.targets.get(a.dcc, [])
                if not tl:
                    txt, col = "not on this PC", C_DIM
                else:
                    on = [t for t in tl if t.state == "installed"]
                    if len(on) == len(tl):
                        txt, col = "✓ " + "  ".join(t.label.replace(" shelf", "") for t in tl
                                                    if not t.label.startswith("module")), C_OK
                    elif on:
                        txt, col = "partly  ·  %d of %d" % (len(on), len(tl)), C_WARN
                    elif any(t.state == "other root" for t in tl):
                        txt, col = "points to another drive", C_WARN
                    elif a.dcc == "blender" and all(t.state == "unknown" for t in tl):
                        txt, col = "found " + ", ".join(t.label for t in tl), C_DIM
                    else:
                        txt, col = "not installed", C_DIM
                it.setText(COL_PC, txt.strip())
                it.setForeground(COL_PC, QtGui.QColor(col))
            else:
                it.setText(COL_PC, "used by every toolbar")
                it.setForeground(COL_PC, QtGui.QColor(C_DIM))
        self.tree.blockSignals(False)
        self._show_details()
        self._update_buttons()

    def _paint_remote(self, a):
        it = self.items[a.key]
        inst = network.installed(self.root, a)
        if a.key in self.remote_err:
            it.setText(COL_GH, "can't reach")
            it.setForeground(COL_GH, QtGui.QColor(C_ERR))
            it.setToolTip(COL_GH, self.remote_err[a.key])
            return
        r = self.remote.get(a.key)
        if r is None:
            it.setText(COL_GH, "" if self.offline else "…")
            return
        if inst is None:
            it.setText(COL_GH, "%s  available" % r["version"])
            it.setForeground(COL_GH, QtGui.QColor(C_TEXT))
        elif network.is_newer(r["version"], inst["version"]):
            it.setText(COL_GH, "↑ %s" % r["version"])
            it.setForeground(COL_GH, QtGui.QColor(C_NEW))
        else:
            it.setText(COL_GH, "up to date")
            it.setForeground(COL_GH, QtGui.QColor(C_OK))

    def _show_details(self):
        a = self.current()
        if a is None:
            return
        inst = network.installed(self.root, a)
        self.lbl_title.setText(("Studio Toolbar for " + a.label) if a.dcc else "Studio Toolbar · " + a.label)
        lines = ['<a style="color:%s" href="https://github.com/%s">%s</a>' % (C_ACCENT, a.repo, a.repo)]
        lines.append("Drive: %s" % network.app_dir(self.root, a))
        if inst:
            lines.append("Installed %s%s%s" % (inst["version"],
                                               ("  ·  " + inst["date"]) if inst["date"] else "",
                                               ("  ·  by " + inst["by"]) if inst["by"] else ""))
        else:
            lines.append("Not on the drive yet")
        b = network.backup_info(self.root, a)
        if b:
            lines.append("Rollback available: back to %s" % (b.get("from") or "nothing"))
        self.lbl_info.setText("<br>".join(lines))
        if a.dcc:
            tl = self.targets.get(a.dcc, [])
            if not tl:
                self.lbl_pc.setText("<span style='color:%s'>%s isn't installed on this PC</span>" % (C_DIM, a.label))
            else:
                rows = []
                for t in tl:
                    sym, col = STATE_TEXT.get(t.state, ("?", C_DIM))
                    note = t.note or {"other root": "reads the toolbar from another folder",
                                      "missing": "not hooked yet"}.get(t.state, "")
                    rows.append("<span style='color:%s'>%s</span>&nbsp; <b>%s</b>%s<br>"
                                "<span style='color:%s; font-size:8pt'>%s</span>" % (
                                    col, sym, t.label, ("  ·  " + note) if note else "", C_DIM, t.path))
                self.lbl_pc.setText("<br>".join(rows))
        else:
            self.lbl_pc.setText("<span style='color:%s'>Nothing to hook — the toolbars read it from the drive</span>"
                                % C_DIM)
        r = self.remote.get(a.key)
        if r:
            self.notes.setMarkdown("**%s**\n\n%s" % (r["version"], r["notes"] or "_No notes_"))
        elif a.key in self.remote_err:
            self.notes.setMarkdown("_Can't reach GitHub: %s_\n\nUse **Install from ZIP…** with a ZIP downloaded "
                                   "on another machine." % self.remote_err[a.key])
        else:
            self.notes.setMarkdown("_Check GitHub to see the latest version._")

    def _update_buttons(self):
        ch = self.checked()
        tb = [k for k in ch if apps.find(k).dcc]
        idle = not self.busy
        self.b_update.setEnabled(idle and bool(ch) and bool(self.remote))
        self.b_update.setText("Update drive  ·  %d" % len(ch) if ch else "Update drive")
        self.b_local.setEnabled(idle and bool(tb))
        self.b_unlocal.setEnabled(idle and bool(tb))
        a = self.current()
        self.b_rollback.setEnabled(idle and a is not None and network.backup_info(self.root, a) is not None)
        self.b_zip.setEnabled(idle)
        self.b_check.setEnabled(idle)

    # -- GitHub ---------------------------------------------------------------

    def check_github(self):
        def work(progress):
            out, err = {}, {}
            for n, a in enumerate(apps.APPS):
                progress(n, len(apps.APPS), "Checking %s…" % a.label)
                try:
                    out[a.key] = network.available(a)
                except Exception as exc:  # noqa: BLE001
                    err[a.key] = str(exc)
            me = None
            if selfupdate.frozen():
                try:
                    me = selfupdate.check()
                except Exception:  # noqa: BLE001
                    pass
            return out, err, me

        self._run(work, (), self._github_done, "Checking GitHub…")

    def _github_done(self, res):
        self.remote, self.remote_err, self.self_update = res
        self.tree.blockSignals(True)
        n = 0
        for a in apps.APPS:
            self._paint_remote(a)
            inst = network.installed(self.root, a)
            r = self.remote.get(a.key)
            if r and inst and network.is_newer(r["version"], inst["version"]):
                self.items[a.key].setCheckState(0, QtCore.Qt.Checked)
                n += 1
        self.tree.blockSignals(False)
        self._show_details()
        self._update_buttons()
        if self.self_update:
            self.lbl_banner.setText("<b style='color:%s'>Installer %s is out</b> — you have %s"
                                    % (C_NEW, self.self_update["version"], VERSION))
            self.banner.show()
        if self.remote_err and not self.remote:
            self.status("Can't reach GitHub from this PC — Install from ZIP works offline", C_ERR)
        elif n:
            self.status("%d update%s on GitHub — ticked, click Update drive" % (n, "" if n == 1 else "s"), C_NEW)
        else:
            self.status("Everything on the drive is up to date" if not self.remote_err else
                        "Checked  ·  %d app%s unreachable" % (len(self.remote_err), "" if len(self.remote_err) == 1 else "s"),
                        C_OK if not self.remote_err else C_WARN)

    # -- actions --------------------------------------------------------------

    def _ensure_root(self):
        if os.path.isdir(self.root):
            return True
        r = QtWidgets.QMessageBox.question(self, "Studio drive", "%s doesn't exist.\n\nCreate it?" % self.root)
        if r != QtWidgets.QMessageBox.Yes:
            return False
        try:
            os.makedirs(self.root)
        except OSError as exc:
            self.status("Can't create %s: %s" % (self.root, exc.strerror or exc), C_ERR)
            return False
        return True

    def _with_shared(self, keys):
        """A toolbar needs the shared library: added when it isn't on the drive or is out of date."""
        keys = list(keys)
        if any(apps.find(k).dcc for k in keys) and "shared" not in keys:
            inst = network.installed(self.root, apps.find("shared"))
            r = self.remote.get("shared")
            if inst is None or (r and network.is_newer(r["version"], inst["version"])):
                keys.insert(0, "shared")
        return keys

    def on_update_drive(self):
        keys = [k for k in self._with_shared(self.checked()) if k in self.remote]
        if not keys or not self._ensure_root():
            return
        root, remote = self.root, dict(self.remote)

        def work(progress):
            out = []
            for k in keys:
                a = apps.find(k)
                out.append((a, network.update(root, a, progress=progress, info=remote[k])))
            return out

        self._run(work, (), self._update_done, "Updating the drive…")

    def _update_done(self, res):
        kept = []
        for a, r in res:
            kept += ["%s: %s" % (a.label, f) for f in r["kept"]]
        self.refresh_local()
        names = ", ".join("%s %s" % (a.label, r["version"]) for a, r in res)
        self.status("Drive updated  ·  %s%s" % (names, "  ·  %d edited file%s kept" % (
            len(kept), "" if len(kept) == 1 else "s") if kept else ""), C_WARN if kept else C_OK)
        if kept:
            self.lbl_status.setToolTip("Kept as you edited them:\n" + "\n".join(kept[:30]))
        for it in self.items.values():
            it.setCheckState(0, QtCore.Qt.Unchecked)

    def on_install_local(self):
        keys = [k for k in self.checked() if apps.find(k).dcc]
        missing = [k for k in keys if network.installed(self.root, apps.find(k)) is None]
        if missing:
            names = ", ".join(apps.find(k).label for k in missing)
            if not all(k in self.remote for k in missing):
                self.status("%s isn't on the drive yet — Update drive (or Install from ZIP) first" % names, C_WARN)
                return
            r = QtWidgets.QMessageBox.question(
                self, "Install on this PC", "%s isn't on the studio drive yet.\n\nInstall it there first?" % names)
            if r != QtWidgets.QMessageBox.Yes or not self._ensure_root():
                return
        root, env, remote = self.root, self.env, dict(self.remote)
        first = self._with_shared(missing) if missing else []

        def work(progress):
            for k in first:
                network.update(root, apps.find(k), progress=progress, info=remote[k])
            out = []
            for n, k in enumerate(keys):
                a = apps.find(k)
                progress(n, len(keys), "Installing %s on this PC…" % a.label)
                try:
                    out.append((a, local.install(root, a.dcc, env), None))
                except Exception as exc:  # noqa: BLE001
                    out.append((a, [], str(exc)))
            try:
                local.set_root_env(root)
            except Exception:  # noqa: BLE001
                pass
            return out

        self._run(work, (), self._local_done, "Installing on this PC…")

    def _local_done(self, res):
        self.refresh_local()
        ok = ["%s (%s)" % (a.label, ", ".join(l for l, _m in done)) for a, done, err in res if not err]
        bad = ["%s: %s" % (a.label, err) for a, _d, err in res if err]
        msg = ("Installed on this PC  ·  " + "  ·  ".join(ok)) if ok else ""
        if bad:
            self.status((msg + "  ·  " if msg else "") + "  ·  ".join(bad), C_ERR if not ok else C_WARN)
        else:
            self.status(msg + "  ·  restart the programs to load them", C_OK)
        for it in self.items.values():
            it.setCheckState(0, QtCore.Qt.Unchecked)

    def on_uninstall_local(self):
        keys = [k for k in self.checked() if apps.find(k).dcc]
        names = ", ".join(apps.find(k).label for k in keys)
        r = QtWidgets.QMessageBox.question(
            self, "Uninstall from this PC", "Take Studio Toolbar out of %s on this PC?\n\n"
            "Only what the installer added is removed; the studio drive is not touched." % names)
        if r != QtWidgets.QMessageBox.Yes:
            return
        root, env = self.root, self.env

        def work(progress):
            return [(apps.find(k), local.uninstall(root, apps.find(k).dcc, env)) for k in keys]

        def done(res):
            self.refresh_local()
            self.status("Removed from this PC  ·  %s" % ", ".join(a.label for a, _d in res), C_OK)

        self._run(work, (), done, "Uninstalling…")

    def on_rollback(self):
        a = self.current()
        b = network.backup_info(self.root, a) if a else None
        if not b:
            return
        r = QtWidgets.QMessageBox.question(
            self, "Rollback", "%s on the drive: back from %s to %s?\n\nEvery PC gets the previous version "
            "the next time it starts the toolbar." % (a.label, b.get("to"), b.get("from") or "nothing"))
        if r != QtWidgets.QMessageBox.Yes:
            return
        root = self.root
        self._run(lambda progress: network.rollback(root, a), (),
                  lambda v: (self.refresh_local(), self.status("%s rolled back to %s" % (a.label, v or "nothing"),
                                                               C_OK)), "Rolling back…")

    def on_install_zip(self):
        paths, _f = QtWidgets.QFileDialog.getOpenFileNames(
            self, "Install from ZIP", os.path.expanduser("~/Downloads"),
            "Studio Toolbar releases (StudioToolbar-*.zip);;ZIP (*.zip)")
        if not paths or not self._ensure_root():
            return
        jobs, unknown = [], []
        for p in paths:
            idn = network.identify_zip(p)
            if not idn or idn[0] not in apps.BY_KEY:
                unknown.append(os.path.basename(p))
            else:
                jobs.append((apps.find(idn[0]), p, idn[1]))
        if unknown:
            self.status("Not a Studio Toolbar release: %s" % ", ".join(unknown), C_WARN)
        if not jobs:
            return
        root = self.root

        def work(progress):
            return [(a, network.install_zip(root, a, p, v, progress=progress)) for a, p, v in jobs]

        self._run(work, (), self._update_done, "Installing from ZIP…")

    def on_pick_root(self):
        d = QtWidgets.QFileDialog.getExistingDirectory(self, "Studio drive folder for the toolbars",
                                                       self.root if os.path.isdir(self.root) else "")
        if d:
            self.set_root(os.path.normpath(d))

    def set_root(self, root):
        self.root = root
        settings.save(root=root)
        self.refresh_local()
        self.status("Studio drive: %s" % root, C_OK)

    def on_self_update(self):
        info = self.self_update
        if not info:
            return

        def work(progress):
            selfupdate.apply(info, progress=lambda d, t: progress(d, t, "Downloading the installer…"))
            return True

        self._run(work, (), lambda _r: QtWidgets.QApplication.quit(), "Updating the installer…")


def main(env=None):
    app = QtWidgets.QApplication.instance() or QtWidgets.QApplication(sys.argv)
    app.setApplicationName("Studio Toolbar Installer")
    w = InstallerWindow(env=env)
    w.show()
    return app.exec()
