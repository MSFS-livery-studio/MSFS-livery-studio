# MSFS Livery Studio

MSFS Livery Studio is an experimental Windows desktop editor for creating Microsoft Flight Simulator aircraft liveries.

## Current status

**v0.5.0 Alpha**

The current aircraft profile is the FlyByWire A380X. This alpha build uses UV-island guides derived from user-supplied A380X paintkit model data and is still under active development.

## Current features

- English desktop UI
- UV sheet-based paint editor
- Brush, eraser and fill tools
- Logo and text objects
- Layer management
- Undo / redo
- A380X profile support
- Project save / load
- Package helper tools
- Graphical Windows installer

## Repository layout

```text
MSFS-Livery-Studio/
├─ main.go
├─ tools.go
├─ installer.go
├─ go.mod
├─ Profiles/
│  └─ A380X/
│     ├─ profile.json
│     ├─ guides/
│     └─ masks/
├─ build.ps1
├─ build.cmd
└─ LICENSE_NOTICES.txt
```

## Build on Windows

Requirements:

- Windows 10 or 11 x64
- Go 1.22 or newer
- PowerShell 5.1 or newer

Run:

```powershell
.\build.ps1
```

or double-click:

```text
build.cmd
```

The build script creates:

```text
dist/MSFS Livery Studio.exe
dist/MSFS_Livery_Studio_Setup_v0.4.4.exe
```

The installer is compiled as a Windows GUI application, so it does not intentionally open console windows during installation.

## Important notice

The original A380X OBJ, FBX and MTL paintkit/model files are not included in this repository.

The A380X UV guide images in this project were generated from model files supplied by the user. Verify redistribution permission for those derived assets before publishing or redistributing them publicly.

This project is not affiliated with or endorsed by Microsoft, Airbus, FlyByWire Simulations, or the developers of Microsoft Flight Simulator.
