# Keyman keyboards (fixtures)

23 keyboard sources (`.kmn`, their `.keyman-touch-layout` and `.kps`) and one package source with three keyboards
(`syriac_aramaic`, whose keyboards are `aramaic_hebrew`, `syriac_arabic` and `syriac_phonetic` here), copied
unchanged from https://github.com/keymanapp/keyboards at commit `46980ce526144edac7556b7ca4b8a10b7ab7fffa`
(folders `release/<group>/<id>/source/` and `release/packages/syriac_aramaic/source/`). Each folder keeps the
keyboard's own `LICENSE.md` (MIT). Used by the tests of `format/kmn`, `format/keymantouch` and the `.kmn` import and
export (seeds, round trips, the package import); see NOTICE.
