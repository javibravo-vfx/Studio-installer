# App catalogue and private updates — setup

The existing public updater remains available. Studio Installer 0.6.2+ reads the catalogue from the HTTPS service; the built-in and last-known app lists are its offline fallback. Private apps
install and update with the same buttons as public ones on a PC with an access
key (0.6.4+); without a key they install from their ZIP. No GitHub login or PAT is needed on the PC.

The service uses one access key for the owner; it is not bundled with the exe.
Gumroad license validation can replace/extend the authorization function later.
The tools themselves still run offline and never read a license.

## Manage the live app list

For this installation, edit `apps.json` in [Studio-Updates](https://github.com/javibravo-vfx/Studio-Updates), not the template in this repo. The registry is the single authority for the enabled list and public/private release channels. Change `enabled` to false to retire an app without uninstalling it; keep key and installation layout unchanged. New portable Windows apps and Max add-ons can be registered with their ZIP pattern and install layout. Existing toolbar hooks remain compiled into the installer. For protected sources, grant the source mirror PAT read access; keep source releases private. Never make Studio-Updates public. Public access in the catalogue does not change GitHub repo visibility.

## 1. Private distribution repository

Create **javibravo-vfx/Studio-Updates** as **private**. Copy the contents of
`distribution/repo/` (including the hidden workflow) into its main branch.
Create an Actions secret named `SOURCE_READ_TOKEN`: a fine-grained, read-only
Contents token scoped to Max2ALL, StudioDriving-lab and StudioOutliner-max.
The workflow uses its own repository token for distribution writes. It refuses
to mirror into a public repository. It copies only matching add-on release ZIPs
and their public-facing metadata, never a source checkout. Run it manually
once; it also runs hourly. Source releases remain private. Max2ALL needs a
stable release built using its existing `python dev/build_release.py` script
before it can be mirrored.

## 2. Deploy the authorization service

Use a Cloudflare Worker (or adapt the same small HTTPS API to another host).
From `distribution/worker/`, create a Worker using Wrangler and deploy after
configuration. The public catalog endpoints return version, size, checksum
and release notes only; there is no public download URL.

Create a *separate* fine-grained GitHub read token scoped only to the private
Studio-Updates repo (Contents: read). Set it as a Worker secret called
`GITHUB_READ_TOKEN`. Never put it into a workflow file, app settings or chat.
Generate a random URL-safe owner access key locally, e.g. with Python:

```sh
python3 -c 'import secrets; print(secrets.token_urlsafe(32))'
```

Store the SHA-256 hex hash of that key as the Worker secret
`OWNER_KEY_SHA256`, not the plaintext key. On your own terminal, use
`npx wrangler secret put GITHUB_READ_TOKEN` and
`npx wrangler secret put OWNER_KEY_SHA256`. Run `npx wrangler deploy`.
Only the service has a GitHub credential. It streams a private release asset,
follows GitHub's signed object-storage redirect without its token, and disables
caching of the ZIP. A version change between catalog and download is rejected;
the installer must check again.

## 3. Enable two-click updates in Studio Installer

Create a small text file named `studio-update-access.json` on the authorized PC
(not on the NAS or in GitHub) with both the service origin and the random key:

```json
{"url":"https://YOUR-WORKER.YOUR-SUBDOMAIN.workers.dev","key":"YOUR_RANDOM_KEY"}
```

In Studio Installer choose **Settings > Import private update access…** and select
that file. After validation, access is encrypted using Windows DPAPI in the
current Windows user's `.studio-toolbar/update-access.dat`. Delete the
plaintext import file afterwards. Using the protected import does not require
a GitHub login. The owner key can be revoked by rotating the Worker secret.
For automated deployments/testing, environment variables
`STUDIO_UPDATES_URL` and `STUDIO_UPDATES_KEY` can instead be provided locally.

An already-installed add-on is automatically ticked when a newer version is
available. A private app that is not installed shows its
version and an **Install** button; it is not ticked by itself. The installer
validates the download size and SHA-256, confirms the add-on manifest identity
and version, and uses the existing ZIP install/backup/rollback. Native
packages such as Studio Outliner are mirrored to the current PC when Max is
detected, just like the existing ZIP installer; close 3ds Max before updating.

Studio Installer does **not** deploy a Worker, create credentials or enable Gumroad
licenses by itself. Deployment depends on the owner's private repo and service
account. Until configured, existing public updates and ZIP installs continue
to work as before.
