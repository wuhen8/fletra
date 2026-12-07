package main

import (
	"context"

	"github.com/egoist/mygo/ui"
)

type hostKeyPromptRequest struct {
	ctx         context.Context
	address     string
	fingerprint string
	keyType     string
	reply       chan HostKeyDecision
}

// promptHostKey is installed into Hub in the production window. The SSH
// handshake blocks here until the user chooses, so the connection proceeds
// with the exact key that was shown.
func (d *desk) promptHostKey(ctx context.Context, address, fingerprint, keyType string) (HostKeyDecision, error) {
	req := &hostKeyPromptRequest{
		ctx:         ctx,
		address:     address,
		fingerprint: fingerprint,
		keyType:     keyType,
		reply:       make(chan HostKeyDecision, 1),
	}
	d.update(func() { d.enqueueHostKeyPrompt(req) })
	select {
	case decision := <-req.reply:
		return decision, nil
	case <-ctx.Done():
		d.update(func() { d.removeHostKeyPrompt(req) })
		return HostKeyDecisionCancel, ctx.Err()
	}
}

func (d *desk) enqueueHostKeyPrompt(req *hostKeyPromptRequest) {
	if d.hostKeyCurrent != nil {
		d.hostKeyQueue = append(d.hostKeyQueue, req)
		return
	}
	d.showHostKeyPrompt(req)
}

func (d *desk) showHostKeyPrompt(req *hostKeyPromptRequest) {
	d.hostKeyCurrent = req
	d.hostKeyModal = true
}

func (d *desk) showNextHostKeyPrompt() {
	if len(d.hostKeyQueue) == 0 {
		d.hostKeyCurrent = nil
		d.hostKeyModal = false
		return
	}
	next := d.hostKeyQueue[0]
	d.hostKeyQueue = d.hostKeyQueue[1:]
	d.showHostKeyPrompt(next)
}

func (d *desk) removeHostKeyPrompt(req *hostKeyPromptRequest) {
	if d.hostKeyCurrent == req {
		d.showNextHostKeyPrompt()
		return
	}
	for i, queued := range d.hostKeyQueue {
		if queued == req {
			d.hostKeyQueue = append(d.hostKeyQueue[:i], d.hostKeyQueue[i+1:]...)
			return
		}
	}
}

func (d *desk) resolveHostKeyPrompt(decision HostKeyDecision) {
	req := d.hostKeyCurrent
	d.hostKeyCurrent = nil
	d.hostKeyModal = false
	if req != nil {
		select {
		case req.reply <- decision:
		default:
		}
	}
	d.showNextHostKeyPrompt()
}

func (d *desk) hostKeyModalView(c *ui.Context) {
	if !d.hostKeyModal || d.hostKeyCurrent == nil {
		return
	}
	req := d.hostKeyCurrent
	t := c.Theme()
	resolved := false
	modalCard(c, modalOptions{
		Open:         &d.hostKeyModal,
		Width:        520,
		Title:        L("首次连接，确认主机指纹"),
		Subtitle:     req.address,
		SubtitleMono: true,
	}, func() {
		ui.Text(c, L("这是第一次连接这台服务器。请与服务器管理员核对下面的指纹；确认后再选择保存，或仅本次登录。")).
			FontSize(11).TextColor(t.TextMuted)
		ui.Column(c).Padding(12, 14).Gap(6).Radius(9).Background(t.SurfaceHover).Border(1, t.Border).Children(func() {
			ui.Text(c, L("SHA256 指纹")).FontSize(10).TextColor(t.TextMuted)
			ui.Text(c, req.fingerprint).Font("monospace").FontSize(12).Selectable()
			ui.Text(c, req.keyType).Font("monospace").FontSize(10).TextColor(t.TextMuted)
		})
	}, func() {
		ui.Text(c, L("保存后会固定此指纹，之后变化会阻止登录；单次登录不会写入记录，下次仍会询问。")).
			FontSize(10).TextColor(t.TextMuted).Grow(1)
		modalCancelButton(c, func() {
			resolved = true
			d.resolveHostKeyPrompt(HostKeyDecisionCancel)
		})
		if ui.Button(c, L("单次登录")).Clicked() {
			resolved = true
			d.resolveHostKeyPrompt(HostKeyDecisionOnce)
		}
		if ui.PrimaryButton(c, L("保存并连接")).Clicked() {
			resolved = true
			d.resolveHostKeyPrompt(HostKeyDecisionSave)
		}
	})
	if !resolved && !d.hostKeyModal {
		d.resolveHostKeyPrompt(HostKeyDecisionCancel)
	}
}
