# giellalt keyboard bundles (kbdgen)

Twelve kbdgen bundles of the GiellaLT keyboard repositories (https://github.com/giellalt/keyboard-<code>), MIT
licence (`LICENSE`, the same text in every repository). Copied unchanged at the commits below, without their
`resources/` folders (icons and installer images), except `keyboard-sme`, which keeps them. They are the corpus of
`convert/kbdgenkbl` (docs/kbdgen.md §5): each layout imports, writes as `.kbl.json` and round-trips through an
exported bundle; `testdata/kbdgen/` holds the loss kinds each import reports.

| repository | commit |
|---|---|
| `keyboard-sme` | c2b103be74a1ee147dc9418adfb475b3ca372277 |
| `keyboard-nds` | 4d9f8d25309c2b5b8a46f82f197e75cb360ccc08 |
| `keyboard-gvp` | ede6c995a77f2fc63e8e0c21ed7e9709090f1ebc |
| `keyboard-crk` | fd7998049f2bc793b660391eb2463c1020889029 |
| `keyboard-ces` | a448dedfb6ce0e84e4941eece3b05242c749ec63 |
| `keyboard-wac` | d8140287703905c9cc9f486bd3423b389216ec77 |
| `keyboard-yid` | 70fdf4f5df91643ad907de3155efce0034150b30 |
| `keyboard-grn` | 9d8c4bbeef71cf8529e4a3d1966b61ce8fac9902 |
| `keyboard-ckt` | 45d3fbaf9714f61c7a3b6f036a4edd903ab71667 |
| `keyboard-smj` | 548eb3eff03bf9ef19408994cfd5c06c4026e3a9 |
| `keyboard-fao` | 8db93d9806ffdb0b91225e7181c3123041f90217 |
| `keyboard-see` | 2ff7d3edeb7d35fd1463912e2d186b4931135fdd |

Chosen for their shapes: several layouts in one bundle (sme, crk, nds, smj), hardware only (nds, ckt), touch only
(ces, see), a tab inside a layer (nds-NL), an iOS block kbdgen does not have (gvp, `iGvp-12in`), a plain scalar on
several lines (wac), Cree syllabics (crk), Hebrew script (yid), a layout with neither hardware nor touch sections
(grn), Faroese (fao).
