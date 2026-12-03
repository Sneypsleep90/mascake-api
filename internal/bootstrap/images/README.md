# Demo cake photographs

These are the existing product photographs from the companion MAS_Cake Android
project (`app/src/main/res/drawable/cake_*`), copied without image modification.
`catalog.json` retains each source drawable name in `imageKey` and maps it to a
stable `/uploads/<cake UUID>.jpg|png` URL.

The seed binary embeds the 20 JPEG/PNG files and installs them in `UPLOADS_DIR`.
No external image provider, Android checkout or network connection is needed at
seed time. Repeat runs preserve existing identical files and reject conflicting
contents without overwriting them.
