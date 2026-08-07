# MSFS Livery Studio v0.5.1 Alpha — Performance Hotfix

This release focuses on responsiveness and fixes the main v0.5.0 freeze path.

## Fixed
- 3D preview rendering no longer runs inside the Windows `WM_PAINT` handler.
- Orbit and zoom requests are rendered on a background worker instead of blocking the UI thread.
- Repeated mouse-move requests are coalesced so the renderer does not build an unbounded queue.
- Interactive 3D dragging uses a lighter 360x215 render; release/idle uses 560x334.
- Per-triangle preview colors are cached separately from the camera render, avoiding repeated 1024x1024 surface composition on every orbit frame.
- The software triangle rasterizer now writes directly to the image pixel buffer instead of calling `SetRGBA` for every pixel.

## Behavior
- 3D Preview may briefly show the previous frame while a new frame is being rendered. This is intentional: the UI remains responsive instead of freezing.
- UV sheets remain hidden from the normal workflow. The user paints simplified aircraft surface views and export performs the hidden UV bake.

## Alpha status
Automatic projection and package generation are still alpha features. Verify exported liveries in Microsoft Flight Simulator before distribution.
