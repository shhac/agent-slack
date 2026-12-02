package slack

import "strings"

// Channel resolution is the most-repeated awkward lookup: name→ID has no Slack
// API and falls back to paginating the whole workspace. Two per-workspace
// caches back it — a name→ID index and an ID→CompactChannel entity store —
// each a single-key open/get or open/set/save (channels are looked up one or
// two at a time per command, so re-reading the small file is cheap).

func validChannel(_ string, ch CompactChannel) bool { return ch.ID != "" }

func (c *Client) channelNameCache() *cacheSnapshot[string] {
	return openCacheFor[string](c, cacheCategoryChannelNames, cacheTTLOf(c.cache).ChannelNames, nil)
}

func (c *Client) channelCache() *cacheSnapshot[CompactChannel] {
	return openCacheFor(c, cacheCategoryChannels, cacheTTLOf(c.cache).Channels, validChannel)
}

func (c *Client) cachedChannelID(name string) (string, bool) {
	return c.channelNameCache().get(strings.ToLower(name))
}

// channelsComplete reports whether every named channel was enumerated within
// the completeness window — so a #name miss is authoritative.
func (c *Client) channelsComplete() bool {
	return c.channelNameCache().isComplete(cacheTTLOf(c.cache).ChannelsComplete)
}

// markChannelsComplete records a full named-channel enumeration on the name
// index. Best-effort.
func (c *Client) markChannelsComplete() {
	snap := c.channelNameCache()
	snap.markComplete()
	snap.save()
}

func (c *Client) cacheChannelID(name, id string) {
	cacheSet(c.channelNameCache(), strings.ToLower(name), id, name != "" && id != "")
}

// warmChannelCache records channels a list command already fetched into the
// entity store and the name→ID index, so channel completions and later
// name→ID lookups are populated without their own API calls. Batched (one
// save per store) and best-effort. DMs go in the entity store (for ID→meta)
// but not the name index (they have no stable name).
func (c *Client) warmChannelCache(channels []CompactChannel) {
	entity := c.channelCache()
	names := c.channelNameCache()
	for _, ch := range channels {
		if ch.ID == "" {
			continue
		}
		entity.set(ch.ID, ch)
		if ch.Name != "" && !ch.IsIM {
			names.set(strings.ToLower(ch.Name), ch.ID)
		}
	}
	entity.save()
	names.save()
}

// recordChannelRename repoints the caches at a renamed channel. The old name
// has to leave the name index, not just be joined by the new one: Slack frees
// it for another channel, and a stale entry would send #old-name here.
func (c *Client) recordChannelRename(renamed CompactChannel) {
	c.channelInfoCache().forget()
	names := c.channelNameCache()
	for name, entry := range names.data.Entries {
		if entry.Value == renamed.ID {
			delete(names.data.Entries, name)
			names.changed = true
		}
	}
	names.save()
	c.warmChannelCache([]CompactChannel{renamed})
}

func (c *Client) cachedChannel(channelID string) (CompactChannel, bool) {
	return c.channelCache().get(channelID)
}

// channelInfoCache holds the full raw conversations.info object per channel, on
// the short Get TTL — distinct from the channels entity store (compact, list-
// warmed, partial: no member count). `channel get` reads/writes this so it
// serves a complete record (and --full) from cache; completions/resolution
// keep using the entity store.
func (c *Client) channelInfoCache() *cacheSnapshot[map[string]any] {
	return openCacheFor[map[string]any](c, "channel-info", cacheTTLOf(c.cache).Get,
		func(_ string, raw map[string]any) bool { return getStr(raw, "id") != "" })
}

func (c *Client) cacheChannelInfo(channelID string, raw map[string]any) {
	cacheSet(c.channelInfoCache(), channelID, raw, channelID != "" && getStr(raw, "id") != "")
}

func (c *Client) cacheChannel(ch CompactChannel) {
	if ch.ID == "" {
		return
	}
	cacheSet(c.channelCache(), ch.ID, ch, true)
	// A known channel also fills the name index, so a later name lookup is free.
	if ch.Name != "" {
		c.cacheChannelID(ch.Name, ch.ID)
	}
}
