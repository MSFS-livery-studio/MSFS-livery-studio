# MSFS Livery Studio v0.5.0 Alpha

## Major workflow change

v0.5.0 replaces the normal UV-sheet editor with a **Surface Designer** workflow.

Users design clean aircraft surfaces while MSFS Livery Studio handles the internal texture projection automatically.

## Added

- Body Left / Right / Top / Bottom surface canvases
- Tail Left / Right surface canvases
- Wings Top / Bottom surface canvases
- Engine 1 / 2 / 3 / 4 surface canvases
- Automatic surface-to-A380X texture projection
- Interactive 3D Preview
  - orbit by dragging
  - zoom with the mouse wheel
  - reset camera
- A reduced A380X preview mesh derived from the user-supplied paintkit mesh
- Surface projection profile data and bake maps

## Changed

- Raw UV sheets are hidden from the normal design workflow
- A380X parts are named by aircraft surface rather than texture material
- Export converts the visible surface design into internal game texture sources
- Installer now deploys the v0.5.0 surface projection profile

## Known limitations

- Alpha projection resolution is currently 1024×1024 per working canvas/map
- 3D Preview is approximate and uses a reduced mesh for speed
- Pylons, wing fence, accessories and cockpit-frame detail are not yet mapped to normal Surface Designer canvases
- Exported texture sources still require simulator/package validation
