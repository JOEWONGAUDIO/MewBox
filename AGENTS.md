# MewBox releases

- Use `web/package.json` as the application version for the server and the lower-left sidebar. Keep the Docker image label and fnOS manifest in sync. The DSM build suffix belongs only to the SPK. Keep the Mihomo and Concord versions independent.
- On every version bump, run `make ui-test`, `make fpk-ui-test` and `make spk-ui-test`. Check that the expanded sidebar shows `MewBox · v<release>` after login and after reconnecting to an upgraded service.
- Before publishing, refresh the English and Simplified Chinese README dashboard screenshots with demo data and check the lower-left version in both. Check the release tag, download links and package versions against the same release.
