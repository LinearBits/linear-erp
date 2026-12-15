// Package fonts embeds the fonts used to draw PDFs.
//
// Noto Sans (NotoSans-v2.015, github.com/notofonts/latin-greek-cyrillic) and
// Noto Naskh Arabic (NotoNaskhArabic-v2.021, github.com/notofonts/arabic) are
// the unhinted TTFs from the official release zips, licensed under the SIL
// Open Font License 1.1 (OFL-*.txt beside them).
package fonts

import _ "embed"

var (
	//go:embed NotoSans-Regular.ttf
	NotoSansRegular []byte
	//go:embed NotoSans-Bold.ttf
	NotoSansBold []byte
	//go:embed NotoNaskhArabic-Regular.ttf
	NotoNaskhArabicRegular []byte
	//go:embed NotoNaskhArabic-Bold.ttf
	NotoNaskhArabicBold []byte

	//go:embed OFL-NotoSans.txt
	NotoSansLicense string
	//go:embed OFL-NotoNaskhArabic.txt
	NotoNaskhArabicLicense string
)
