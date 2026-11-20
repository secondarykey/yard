# AGENTS.md

Development overview of Yard. For usage, configuration, and URLs see [README.md](README.md);
for the original specification see [_docs/spec.md](_docs/spec.md); for OS differences in service behavior see [_docs/service.md](_docs/service.md).

## What this is

A proxy server that publishes a set of servers inside an intranet. It starts the programs listed in the
configuration on free ports, monitors them, and forwards requests by URI prefix. `/.yard` is the admin UI.
It ships as a single executable.

**Terminology:** what Yard starts and publishes is called a "server" (`[[server]]` in the configuration,
`config.Server` as a type, `/.yard/servers/...` in URLs). Do not call them "tools", since what gets registered
is not necessarily a tool. Yard's own listen and log settings are `[yard]` (`config.Yard`).

**Name:** the project id is `yard` (Go module, executable, `yard.ini`, `[yard]`, `/.yard`, service name, file names);
the app name people read is **Yard** (UI, page titles, service display name and description, prose in the docs).

**Language:** everything in the repository (code, comments, messages, UI, docs) is written in English,
except `_docs/spec.md`, which is the original Japanese specification and must not be rewritten.

**The only external Go dependencies are `kardianos/service`, `BurntSushi/toml`, `golang.org/x/sys`, and
`wenteasy/log` (slog helpers; standard library only).**
Routing uses `net/http.ServeMux` (method patterns and wildcards), and the UI uses `html/template` + `embed`
with no frontend build. Keep it that way.

## Layout

```
main.go                 entry point, subcommands, service control, logger
version                 Yard's version; main.go embeds it and the admin UI header shows it (server.Version)
internal/config         loading / validating yard.ini, resolving relative paths, admin.allow
  password.go           admin.password_hash (PBKDF2)
  format.go             writing a Config back as yard.ini (for the form editor)
  edit.go               changing one flag of a server in yard.ini (Enabled / Log on the server list)
internal/logfile        Yard's own log and the access log as one file per day (wenteasy/log RollingFileWriter)
internal/proc           server process management (Proc: one server, Manager: all of them and longest match)
  tree_windows.go       groups the process tree with a job object
  tree_unix.go          groups it with a process group
  log_windows.go        opens server output so that it can be renamed while open ({name}-{pid}.log)
  log_other.go          the same elsewhere (plain os.OpenFile)
internal/server         HTTP (forwarding, access log, /.yard)
  admin.go              /.yard pages and JSON API (server list, logs, config editor)
  auth.go               login sessions for /.yard
  tls.go                HTTPS certificate selection and the http → https redirect
  templates/            admin UI HTML
_cmd/hello              server for manual testing
```

## Rules that are easy to break

- **Relative paths are relative to the yard.ini directory (`config.Abs`); logs have fixed names in the log directory.**
  `dir` / `cert` / `key` go through `config.Abs`. `log` / `access_log` are booleans; the files are
  `config.YardLog` / `config.AccessLog` and `{name}-{pid}.log` under `config.Server.LogDir`. A service's working
  directory is System32 or `/`, so never use a path that does not go through these. `command` is resolved as a path
  only when it contains a separator, and then relative to the server's resolved `dir` (as if run after `cd` to it);
  otherwise it is left to PATH lookup (never looked up in `dir`, so that a file of the same name there cannot
  take its place; `proc.notFoundHint` only points at `./name` when the lookup fails and `dir` has it).
- **The default locations are `%APPDATA%\yard\yard.ini` and `%TEMP%\yard`.** `install` registers both
  as absolute paths (`-config` / `-logdir`) in the service. Under LocalSystem `%APPDATA%` / `%TEMP%`
  change to the system's locations, so do not resolve them again at run time.
- **`/.yard` and `local_only` decide the client from `RemoteAddr` only.** Looking at `X-Forwarded-For` or similar allows spoofing.
  Editing the configuration is equivalent to running arbitrary programs, so the default is loopback only.
- **Keep the write endpoints of `/.yard` inside `http.CrossOriginProtection`.** Without it the configuration
  can be rewritten via CSRF. Only `/.yard/health` is outside the restrictions (for monitoring).
- **Login (`server/auth.go`) sits inside `admin.allow` and CSRF protection.** The order is
  restrict → CrossOriginProtection → `POST /login` or authenticate → pages. With `admin.password_hash` set,
  everything but `/health` and `/login` needs a session; browsers without one get `matrix.html` with `Login`.
  Sessions are in memory and remember the hash they logged in with, so a password change ends them.
- **`admin.password_hash` never goes to the browser.** It is `json:"-"`; the form sends `password`
  (absent = keep the one in the file, `""` = off, otherwise a new password that `apiConfigPut` hashes).
  Hashing is PBKDF2 from the standard library (`crypto/pbkdf2`), since x/crypto is not a dependency.
- **Proc state transitions go through `setStateLocked`.** The `ready` channel is open only while `starting`,
  and the forwarding side (`WaitReady`) waits on it. Writing `p.state` directly leaves waiters stuck.
  `Start()` sets `starting` synchronously before spawning the goroutine (so that immediate requests wait).
- **Pass `*os.File` directly as server output (not a pipe).** With a pipe, `cmd.Wait` does not return
  while a grandchild process still holds the pipe.
- **Stopping works on the whole process tree.** On Windows it is a job object (KILL_ON_JOB_CLOSE), so
  servers do not survive even if Yard is killed. On Unix, SIGTERM → SIGKILL to the process group.
- **Applying the configuration (`Manager.Apply`) is diff-based.** Servers whose `config.Server` is equal under
  `reflect.DeepEqual` keep running. Do not give `config.Server` non-comparable values (functions, etc.).
  A changed server is recreated, and started again unless the old one was `stopped`.
- **Enabled / Log on the server list edit yard.ini by one line (`config.SetServerFlag`).** That keeps comments.
  The result must decode to exactly the intended configuration; otherwise it falls back to `config.Format`.
  The read-modify-write runs under the save lock (`Server.EditConfig`).
- **The form editor works on `config.Decode`, not `config.Parse`.** It must show and write back the values
  as written (relative paths, empty = default), never the normalized ones. `config.Format` writes them out;
  a key added to `config.Server` etc. needs a json tag, a line in `Format`, and a field in `config.html`.
- **Validate before saving the configuration.** `SaveConfig` replaces the file via a temporary file only when `config.Parse` succeeds.
- **HTTPS is done by Yard itself (`[yard] cert` / `key`), not by a proxy in front.** A proxy on the same machine
  makes every client loopback, which opens `/.yard` and `local_only` to everyone. `config.Parse` loads the
  key pair (so saving a broken certificate fails); `Server.TLSConfig` takes it from the current configuration
  on each handshake, so a reload renews it. Turning HTTPS on/off and `redirect_addr` need a restart.
  Keep cookies' `Secure` and `X-Forwarded-Proto` derived from `r.TLS`.
  A server's own `https` is only how Yard reaches it: Yard connects over TLS without verifying the
  certificate (the target is `127.0.0.1:{port}`), and it does not change `X-Forwarded-Proto`.
- **Yard's own log is `*slog.Logger`; yard.log and access_log are one file per day, server output one file per start.**
  Server output is passed to the process as `*os.File` (above), so it cannot be split by day; splitting it
  would need a pipe that Yard reads, which can block the server when Yard falls behind.
  The pid is not known until the process exists, so the file is opened as `{name}-starting.log` and renamed to
  `{name}-{pid}.log` right after start (`Proc.nameLog`). On Windows that only works because `openLog` opens it
  with `FILE_SHARE_DELETE`; `os.OpenFile` does not. `Proc.LogFile` is the file of the current or last start.
  The access log has no markers (`DisableMarkers`) so that it stays parseable. `log_compress_days` / `log_keep_days`
  are handed to the writer (`logfile.Options`); wenteasy/log does the compressing and deleting in the background.
  They apply to yard.log and access_log only, not to server output.
  The admin UI reads the current files from the writers (`RollingFileWriter.Path`): the access log through
  `Server.access`, and Yard's own log through `Server.SetYardLog`, since `main.go` sets the logger up first.
- **The Port link (`Status.Direct`) is only for browsers on this machine.** Servers listen on `127.0.0.1`,
  so the server list makes it a link only when the request comes from loopback (`dashboardData.Local`).
- Only `ReadHeaderTimeout` and `IdleTimeout` (between requests) are set on `http.Server`, so that
  SSE / WebSocket / large responses are not cut off.
- **One `httputil.ReverseProxy` serves all servers (`Server.rp`).** `proxy` puts the target in the request
  context (`route`); do not capture per-request values in its closures.
- **Write the access log through `s.access` under `s.mu.RLock` at the end of the request**, not through a
  writer taken at the start: a closed `RollingFileWriter` opens its file again when written to.
- Service: `Start` does not block (it does everything up to listen synchronously and reports failure to the SCM), and `Stop` returns quickly.
  Windows services do not receive signals.
- Do not put usage instructions in the admin UI.

## Build and test

```bash
go build -o yard.exe .
go test ./...
GOOS=linux go vet ./... && GOOS=darwin go vet ./...
```

The `internal/server` tests start the test binary itself with `YARD_TEST_HELPER=1` to act as a server
(`TestMain`). They really start and restart processes, so they take a few seconds.

## Known issues

- Server logs (`log`) get a new file per start but are never deleted; a server that keeps crashing leaves many files.
  The admin UI shows only the file of the current or last start, and loses even that when the server is
  disabled or its log is turned off (the `Proc` is recreated).
- Yard log / Access log show only today's file; older days have to be read from the log directory.
- Pages of the published servers share the origin with `/.yard`, so their scripts can call `/.yard` with the
  logged-in user's session (the cookie is HttpOnly and limited to `/.yard`, but same-origin requests carry it).
- Saving from the form editor rewrites yard.ini without its comments.
- On Windows there is no way to ask a server to stop gracefully; stopping terminates it immediately.
- Grandchild processes created between start and being put in the job object can leak (Windows).
- On Unix, if Yard is killed with SIGKILL, servers are left running (pdeathsig is not used).
- `strip_prefix` does not rewrite absolute paths in HTML or Cookie paths.
- Service registration is unverified on real Windows, Linux, and macOS machines (_docs/service.md).
