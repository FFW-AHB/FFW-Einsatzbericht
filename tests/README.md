# Integration tests

From the repository root, run the app-level integration tests:

```bash
go test ./tests/...
```

Run those tests together with the package-local tests and CI checks:

```bash
go test ./...
go vet ./...
```

On Windows, use the desktop module file as in the Windows workflow:

```bash
go test -mod=readonly -modfile=go.desktop.mod ./...
```

The integration tests read the checked-in frontend, icons, native sources, and example files from the repository root. They use temporary directories for generated reports and settings. The app still embeds its assets when built. Node.js is needed for the JavaScript probes, Firefox for the browser test, and a JDK for the Android JPEG sizing probe. These host-side checks do not replace testing on an Android or iOS device.
