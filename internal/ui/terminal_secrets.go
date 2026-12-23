package ui

func (ts *termState) addSecretMasks(values []string) {
	if len(values) == 0 {
		return
	}
	ts.maskMu.Lock()
	ts.outputMask.Add(values...)
	ts.maskMu.Unlock()
}

func (ts *termState) maskTerminalOutput(data []byte) []byte {
	ts.maskMu.Lock()
	defer ts.maskMu.Unlock()
	return ts.outputMask.Filter(data)
}

func (ts *termState) flushTerminalOutput() []byte {
	ts.maskMu.Lock()
	defer ts.maskMu.Unlock()
	return ts.outputMask.Flush()
}

func (ts *termState) redactTerminalText(text string) string {
	ts.maskMu.Lock()
	defer ts.maskMu.Unlock()
	return ts.outputMask.Redact(text)
}
