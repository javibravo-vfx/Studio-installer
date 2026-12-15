"""
Studio Toolbar Installer.

    StudioToolbarInstaller.exe                      the window
    StudioToolbarInstaller.exe --update             updates every app already on the drive (no window;
                                                    for a scheduled task). Log: <root>\\.stinstaller\\install.log
    StudioToolbarInstaller.exe --install-local      hooks every toolbar on the drive into this PC
    StudioToolbarInstaller.exe --status             prints versions on the drive, GitHub and this PC
    --root <folder>                                 another studio drive folder (default: the saved one,
                                                    else T:\\.studio-toolbar)
    --apps max,nuke                                 only these apps
"""

import argparse
import sys

from . import VERSION, apps, local, network, selfupdate, settings


def _root(args):
    return args.root or settings.load().get("root") or local.DEFAULT_ROOT


def _keys(args, default):
    if not args.apps:
        return default
    keys = [k.strip().lower() for k in args.apps.split(",") if k.strip()]
    bad = [k for k in keys if k not in apps.BY_KEY]
    if bad:
        raise SystemExit("Unknown app: %s (known: %s)" % (", ".join(bad), ", ".join(apps.BY_KEY)))
    return keys


def cli_update(args):
    root = _root(args)
    keys = _keys(args, [a.key for a in apps.APPS if network.installed(root, a) is not None])
    if not keys:
        print("Nothing installed in %s — run the window (or --apps) first" % root)
        return 1
    code = 0
    for k in keys:
        a = apps.find(k)
        try:
            info = network.available(a)
            inst = network.installed(root, a)
            if inst and not network.is_newer(info["version"], inst["version"]):
                print("%-8s %s  up to date" % (k, inst["version"]))
                continue
            r = network.update(root, a, info=info)
            print("%-8s %s -> %s  (%d written, %d kept)" % (k, r["previous"] or "-", r["version"],
                                                             len(r["written"]), len(r["kept"])))
        except Exception as exc:  # noqa: BLE001
            print("%-8s ERROR %s" % (k, exc))
            network.log(root, "%s ERROR %s" % (k, exc))
            code = 2
    return code


def cli_install_local(args):
    root = _root(args)
    keys = _keys(args, [a.key for a in apps.TOOLBARS if network.installed(root, a) is not None])
    code = 0
    for k in keys:
        a = apps.find(k)
        if not a.dcc:
            continue
        try:
            for label, msg in local.install(root, a.dcc):
                print("%-8s %-22s %s" % (k, label, msg))
        except Exception as exc:  # noqa: BLE001
            print("%-8s %s" % (k, exc))
            code = 2
    try:
        local.set_root_env(root)
    except Exception:  # noqa: BLE001
        pass
    return code


def cli_status(args):
    root = _root(args)
    print("Studio drive: %s" % root)
    tg = {}
    for t in local.targets(root):
        tg.setdefault(t.dcc, []).append(t)
    for a in apps.APPS:
        inst = network.installed(root, a)
        try:
            gh = network.available(a)["version"]
        except Exception as exc:  # noqa: BLE001
            gh = "? (%s)" % exc
        pc = ", ".join("%s %s" % (t.label, t.state) for t in tg.get(a.dcc, [])) if a.dcc else ""
        print("%-8s drive %-10s github %-10s %s" % (a.key, inst["version"] if inst else "-", gh, pc))
    return 0


def main(argv=None):
    p = argparse.ArgumentParser(prog="StudioToolbarInstaller", description=__doc__,
                                formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--version", action="version", version=VERSION)
    p.add_argument("--update", action="store_true")
    p.add_argument("--install-local", action="store_true")
    p.add_argument("--status", action="store_true")
    p.add_argument("--root")
    p.add_argument("--apps")
    p.add_argument("--after-update", help=argparse.SUPPRESS)
    for s in (sys.stdout, sys.stderr):
        try:
            s.reconfigure(encoding="utf-8", errors="replace")    # cp1252 consoles
        except (AttributeError, ValueError):
            pass
    args = p.parse_args(argv)
    if args.after_update:
        selfupdate.cleanup(args.after_update)
    if args.update:
        return cli_update(args)
    if args.install_local:
        return cli_install_local(args)
    if args.status:
        return cli_status(args)
    from . import ui
    return ui.main()


if __name__ == "__main__":
    sys.exit(main())
