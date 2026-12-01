package fonts

import (
	"fmt"
	"path/filepath"
	"strings"
)

// FontCharacteristics 字体特征
type FontCharacteristics struct {
	Style  string
	Weight string
}

// GenerateCSS 生成字体 CSS（Komga 兼容模式）
func GenerateCSS(family string, fonts []FontInfo) string {
	// 按 style+weight 分组
	groups := make(map[FontCharacteristics][]FontInfo)
	for _, font := range fonts {
		char := getFontCharacteristics(font.Filename)
		groups[char] = append(groups[char], font)
	}

	var css strings.Builder
	for char, files := range groups {
		css.WriteString(buildFontFaceBlock(family, char, files))
		css.WriteString("\n")
	}

	return css.String()
}

func buildFontFaceBlock(family string, char FontCharacteristics, fonts []FontInfo) string {
	var srcParts []string
	for _, font := range fonts {
		ext := strings.ToLower(filepath.Ext(font.Filename))
		format := ext[1:] // 去掉点号
		switch format {
		case "ttf":
			format = "truetype"
		case "otf":
			format = "opentype"
		}
		srcParts = append(srcParts, fmt.Sprintf("url('%s') format('%s')", font.Filename, format))
	}

	return fmt.Sprintf(`@font-face {
  font-family: '%s';
  src: %s;
  font-weight: %s;
  font-style: %s;
}`, family, strings.Join(srcParts, ", "), char.Weight, char.Style)
}

func getFontCharacteristics(filename string) FontCharacteristics {
	lower := strings.ToLower(filename)
	style := "normal"
	weight := "normal"

	if strings.Contains(lower, "italic") {
		style = "italic"
	}
	if strings.Contains(lower, "bold") {
		weight = "bold"
	}

	return FontCharacteristics{Style: style, Weight: weight}
}
