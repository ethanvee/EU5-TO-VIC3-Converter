# EU5 to Victoria 3 Converter

Turns a Europa Universalis V save into a Victoria 3 mod: map, countries (with their EU5 names and colours), cultures and religions one to one, population one to one, literacy, economy from EU5 buildings, RGOs and tax base, taxation capacity from control, infrastructure from roads and railroads, subjects, alliances, technology and laws.

Written in Go. `cmd/launcher` is the Windows launcher window, `cmd/eu5tovic3` the converter.

## Build (Windows binaries)

```
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o EU5toVic3/EU5ToVic3.exe ./cmd/eu5tovic3
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o EU5ToVic3Launcher.exe ./cmd/launcher
```

Put `data/` and `dist/configuration.txt` next to `EU5ToVic3.exe`. Binary saves need `rakaly.dll` (from the rakaly project, MIT) in the same folder.

See `dist/CHANGES.md` for the version history (V1.0 and +0.01 per update) and `dist/readme.txt` for how to use it.

## Credits

The files in `data/official` come from the [ParadoxGameConverters EU5ToVic3](https://github.com/ParadoxGameConverters/EU5ToVic3) project (MIT licence, see `data/official/LICENSE-EU5ToVic3.txt`).
