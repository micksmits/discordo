package chat

import (
	"cmp"
	"log/slog"
	"slices"

	"github.com/ayn2op/discordo/internal/config"
	"github.com/ayn2op/discordo/internal/ui"
	"github.com/ayn2op/tview"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/gdamore/tcell/v3"
	"github.com/sahilm/fuzzy"
)

type channelEntry struct {
	channel   discord.Channel
	guildName string
}

type channelList []channelEntry

func (cl channelList) String(i int) string {
	e := cl[i]
	if e.guildName != "" {
		return e.guildName + " " + e.channel.Name + " " + e.channel.Name + " " + e.guildName
	}
	return ui.ChannelToString(e.channel)
}

func (cl channelList) Len() int {
	return len(cl)
}

type channelPicker struct {
	*tview.Flex
	input    *tview.InputField
	list     *tview.List
	channels []channelEntry
	filtered []channelEntry
	chatView *View
	cfg      *config.Config
}

func newChannelPicker(v *View) *channelPicker {
	cp := &channelPicker{
		Flex:     tview.NewFlex(),
		input:    tview.NewInputField(),
		list:     tview.NewList(),
		chatView: v,
		cfg:      v.cfg,
	}

	cp.collectChannels()
	cp.filtered = cp.channels

	cp.input.
		SetLabel("> ").
		SetFieldBackgroundColor(tcell.ColorDefault).
		SetChangedFunc(cp.onInputChanged)

	cp.list.
		ShowSecondaryText(true).
		SetHighlightFullLine(true).
		SetWrapAround(true).
		SetSelectedFunc(cp.onSelected)

	cp.updateList()

	cp.
		SetDirection(tview.FlexRow).
		AddItem(cp.input, 1, 0, true).
		AddItem(cp.list, 0, 1, false)

	cp.Box = ui.ConfigureBox(cp.Box, &v.cfg.Theme)
	cp.SetTitle("Channel Picker")
	cp.SetInputCapture(cp.onInputCapture)

	return cp
}

func (cp *channelPicker) isTextChannel(ch discord.Channel) bool {
	switch ch.Type {
	case discord.GuildText, discord.GuildAnnouncement,
		discord.GuildPublicThread, discord.GuildPrivateThread, discord.GuildAnnouncementThread,
		discord.DirectMessage, discord.GroupDM:
		return true
	}
	return false
}

func (cp *channelPicker) collectChannels() {
	state := cp.chatView.state

	guilds, err := state.Cabinet.Guilds()
	if err != nil {
		slog.Error("failed to get guilds", "err", err)
		return
	}

	for _, guild := range guilds {
		channels, err := state.Cabinet.Channels(guild.ID)
		if err != nil {
			slog.Error("failed to get channels", "err", err, "guild_id", guild.ID)
			continue
		}

		for _, ch := range channels {
			if !cp.isTextChannel(ch) {
				continue
			}
			if ch.Type != discord.DirectMessage && ch.Type != discord.GroupDM &&
				!state.HasPermissions(ch.ID, discord.PermissionViewChannel) {
				continue
			}
			cp.channels = append(cp.channels, channelEntry{
				channel:   ch,
				guildName: guild.Name,
			})
		}
	}

	dms, err := state.PrivateChannels()
	if err != nil {
		slog.Error("failed to get private channels", "err", err)
		return
	}

	msgID := func(ch discord.Channel) discord.MessageID {
		if ch.LastMessageID.IsValid() {
			return ch.LastMessageID
		}
		return discord.MessageID(ch.ID)
	}

	slices.SortFunc(dms, func(a, b discord.Channel) int {
		return cmp.Compare(msgID(b), msgID(a))
	})

	for _, ch := range dms {
		cp.channels = append(cp.channels, channelEntry{
			channel:   ch,
			guildName: "",
		})
	}
}

func (cp *channelPicker) onInputChanged(text string) {
	if text == "" {
		cp.filtered = cp.channels
	} else {
		results := fuzzy.FindFrom(text, channelList(cp.channels))
		cp.filtered = make([]channelEntry, len(results))
		for i, r := range results {
			cp.filtered[i] = cp.channels[r.Index]
		}
	}
	cp.updateList()
}

func (cp *channelPicker) updateList() {
	cp.list.Clear()
	for _, entry := range cp.filtered {
		primary := ui.ChannelToString(entry.channel)
		secondary := entry.guildName
		if secondary == "" {
			secondary = "Direct Message"
		}
		cp.list.AddItem(primary, secondary, 0, nil)
	}
}

func (cp *channelPicker) onSelected(index int, _, _ string, _ rune) {
	if index < 0 || index >= len(cp.filtered) {
		return
	}

	entry := cp.filtered[index]
	cp.close()
	cp.chatView.selectChannel(entry.channel.ID)
}

func (cp *channelPicker) close() {
	cp.chatView.RemovePage(channelPickerPageName).SwitchToPage(flexPageName)
}

func (cp *channelPicker) onInputCapture(event *tcell.EventKey) *tcell.EventKey {
	switch event.Key() {
	case tcell.KeyEscape:
		cp.close()
		return nil
	case tcell.KeyEnter:
		idx := cp.list.GetCurrentItem()
		cp.onSelected(idx, "", "", 0)
		return nil
	case tcell.KeyUp, tcell.KeyCtrlK, tcell.KeyCtrlP:
		curr := cp.list.GetCurrentItem()
		if curr > 0 {
			cp.list.SetCurrentItem(curr - 1)
		} else {
			cp.list.SetCurrentItem(cp.list.GetItemCount() - 1)
		}
		return nil
	case tcell.KeyDown, tcell.KeyCtrlJ, tcell.KeyCtrlN:
		curr := cp.list.GetCurrentItem()
		count := cp.list.GetItemCount()
		if curr < count-1 {
			cp.list.SetCurrentItem(curr + 1)
		} else {
			cp.list.SetCurrentItem(0)
		}
		return nil
	case tcell.KeyTab:
		curr := cp.list.GetCurrentItem()
		count := cp.list.GetItemCount()
		if curr < count-1 {
			cp.list.SetCurrentItem(curr + 1)
		} else {
			cp.list.SetCurrentItem(0)
		}
		return nil
	case tcell.KeyBacktab:
		curr := cp.list.GetCurrentItem()
		if curr > 0 {
			cp.list.SetCurrentItem(curr - 1)
		} else {
			cp.list.SetCurrentItem(cp.list.GetItemCount() - 1)
		}
		return nil
	}

	return event
}
