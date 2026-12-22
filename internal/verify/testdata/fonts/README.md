# Fonts for PDF verification

The verification suite pins the Latin, CJK and symbol faces for repeatable
line breaks and page counts. The converter does not embed these test files.
Both faces are distributed under the [SIL Open Font License 1.1](OFL.txt).

- `LiberationSans-Regular.ttf` is the unmodified Liberation Sans 2.1.5 from
  [Ubuntu fonts-liberation2 2.1.5-1](https://archive.ubuntu.com/ubuntu/pool/main/f/fonts-liberation2/fonts-liberation2_2.1.5-1_all.deb).
  Its SHA-256 is `8d91388f1d3604b3b8ae0e3ee2d140e50cd6122f9214514f4aca772540a4076d`.
- `VerifyCJK-Regular.ttf` is a renamed, static 400-weight subset of
  [Noto Sans CJK SC 2.004](https://github.com/notofonts/noto-cjk/blob/f8d157532fbfaeda587e826d4cd5b21a49186f7c/Sans/Variable/TTF/NotoSansCJKsc-VF.ttf).
  It contains the characters used in the Go fixtures that the source face
  supports, including Chinese, Hangul, a check mark and an arrow.

When a fixture adds a character, download the linked variable TTF and run
the following command from this directory with Python and fontTools 4.65.0.
Review the resulting pages before committing the subset. Running the Go
tests requires neither Python nor a font download.

```sh
python3 subset.py /path/to/NotoSansCJKsc-VF.ttf
```
