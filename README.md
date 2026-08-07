# MSFS Livery Studio

MSFS Livery Studio is an experimental Windows desktop livery editor for Microsoft Flight Simulator.

## Current status

**v0.5.1 Alpha — Surface Designer + 3D Preview**

The first aircraft profile is the FlyByWire A380X.

The normal workflow no longer asks the user to paint raw UV texture sheets. Instead, the user paints clean aircraft surface views such as **Body Left**, **Wings Top**, or **Engine 1**. The application converts those surface canvases into the internal A380X texture layout during export.

## Current features

- English Windows desktop UI
- Surface-first livery design workflow
- Body Left / Right / Top / Bottom views
- Tail Left / Right views
- Wings Top / Bottom views
- Engine 1 / 2 / 3 / 4 views
- Brush, eraser and fill tools
- Logo and text objects
- Opposite-side duplication / mirror workflow
- Undo support
- Project save / load
- **Interactive A380X 3D Preview**
  - drag to orbit
  - mouse wheel to zoom
  - reset camera
  - preview updates from the current surface design
- Automatic surface-to-texture projection on export
- A380X package helper tools
- Graphical Windows installer with progress bar

## v0.5.1 architecture

```text
Surface Designer
      ↓
Surface canvases
      ↓
Projection / bake maps
      ↓
Internal A380X texture sources
      ↓
Package Tools
      ↓
MSFS livery package source

        ↘ 3D Preview
```

The supplied A380X paintkit OBJ/FBX/MTL files are **not** included in the repository or installer. The v0.5.1 A380X profile contains derived surface masks, projection maps, and a reduced preview mesh.

## Repository layout

```text
MSFS-Livery-Studio/
├─ main.go
├─ surface_v050.go
├─ tools.go
├─ installer.go
├─ go.mod
├─ Profiles/
│  └─ A380X/
│     ├─ profile.json
│     ├─ surface_guides/
│     ├─ surface_masks/
│     ├─ bake_maps/
│     └─ preview_mesh.bin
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
dist/MSFS_Livery_Studio_Setup_v0.5.1.exe
dist/SHA256SUMS.txt
```

## Alpha limitations

- The editor canvases and automatic bake maps currently work at 1024×1024 internally.
- The 3D preview uses a reduced preview mesh for responsiveness; it is not the full paintkit mesh.
- The main fuselage, wing and engine texture groups are mapped in this alpha. Pylons, wing fence, accessories and cockpit-frame details are not yet exposed as normal Surface Designer canvases.
- Export currently generates texture-source PNGs. Final simulator packaging should still be checked with Package Tools and tested in Microsoft Flight Simulator before public distribution.
- Visual seams and projection edge cases may still need refinement.

## Important notice

The original A380X OBJ, FBX and MTL paintkit/model files are not included in this repository.

The A380X surface masks, bake maps and reduced preview geometry were generated from model files supplied by the user. Redistribution permission for derived assets should be verified before public redistribution.

This project is not affiliated with or endorsed by Microsoft, Airbus, FlyByWire Simulations, or the developers of Microsoft Flight Simulator.


## v0.5.1 performance hotfix
3D preview rendering is asynchronous and coalesced so orbit/zoom operations do not block the Windows UI thread. Interactive renders use a lower working resolution and a higher-quality frame is requested after mouse release.
