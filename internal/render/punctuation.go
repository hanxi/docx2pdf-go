package render

// Word 的「中文版式 → 字符间距控制」写在 w:characterSpacingControl 里。
// "compressPunctuation"（压缩标点符号）与 "compressPunctuationAndJapaneseKana"
// 表示全角标点自带的空白可以被挤掉，最多挤到半角宽。Word 只在一行放不下
// 时才压 —— 能原样放下就保持原宽 —— 所以这里是按需压缩，而不是无条件把
// 标点缩窄。

// punctuationCompressible 报告 rn 是否属于可压缩的全角标点。
//
// 只收录墨迹靠左或居中的标点：挤掉它们右侧的空白不会让墨迹撞上后一个
// 字符。开括号（（〔［｛〈《「『【“）墨迹靠右，Word 挤的是它们的左侧空白，
// 挤右侧会压到墨迹上，所以不在此列。
func punctuationCompressible(rn rune) bool {
	switch rn {
	case '。', '．', '，', '、', '；', '：', '！', '？',
		'）', '］', '｝', '〉', '》', '」', '』', '】', '〕', '〗', '〙', '〛',
		'”', '’', '…', '‥', '・', '〜', '～', '･':
		return true
	}
	return false
}

// compressPunctuationEnabled 报告文档是否要求压缩标点。
func (r *renderer) compressPunctuationEnabled() bool {
	if r.doc == nil {
		return false
	}
	switch r.doc.Settings.CharacterSpacingControl {
	case "compressPunctuation", "compressPunctuationAndJapaneseKana":
		return true
	}
	return false
}

// linePunctuationSlack 返回一行里标点可让出的空白总量。
func linePunctuationSlack(line []atom) float64 {
	var total float64
	for _, a := range line {
		total += a.compressPt
	}
	return total
}

// squeezeLinePunctuation 从行内标点里按可压缩量等比挤出 need 宽度的空白，
// 返回实际挤出的宽度。atom 的 width 就地减小，绘制时后一个 atom 随之前移。
// need 超过可压缩总量时只挤到总量为止 —— 挤不下的部分由调用方的换行逻辑
// 处理。
func squeezeLinePunctuation(line []atom, need float64) float64 {
	total := linePunctuationSlack(line)
	if total <= 0 || need <= 0 {
		return 0
	}
	if need > total {
		need = total
	}
	var applied float64
	for i := range line {
		if line[i].compressPt <= 0 {
			continue
		}
		cut := need * line[i].compressPt / total
		if cut > line[i].compressPt {
			cut = line[i].compressPt
		}
		line[i].width -= cut
		applied += cut
	}
	return applied
}
