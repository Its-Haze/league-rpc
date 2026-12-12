# Updater owns debounce, heartbeat, and reclaim as one goroutine

**Status**: accepted

League's own client silently overwrites our Discord presence if we stop sending updates. Fighting that requires three behaviors working together: an initial debounced send, a periodic heartbeat resend so our presence keeps winning over League's, and a faster "reclaim burst" right after any real change, all serialized so they never race each other on the same Discord connection.

We're consolidating all of that into the existing `discord.Updater` (`internal/discord/updater.go`), which already debounces `State` changes behind a mutex. The debounce timer becomes a repeating ticker instead of a one-shot: after the first real send, `Updater` keeps resending the current presence on a heartbeat cadence, with a shorter interval for a few cycles right after a real change (the "reclaim burst"), until the next real change resets it.

`discord.Client.UpdatePresence`/`ClearPresence` must only ever be called through `Updater`. No separate goroutine touches the Discord connection directly, so `Updater`'s existing `sync.Mutex` is sufficient to serialize debounce, heartbeat, and reclaim against each other.

Considered running debounce, heartbeat, and reclaim as separate goroutines, each owning its own timer, for a cleaner separation of concerns. Rejected it: a single goroutine driven by one ticker covers all three with one clock and one lock, and splitting them apart would only add coordination overhead between goroutines that all touch the same Discord connection anyway.

## Amendment: Discord 2.0 forces a slow cadence (2026-12-12)

The Discord 2.0 desktop client resolves image URLs in `large_image` and `small_image` on every `SET_ACTIVITY`, and drops them when calls arrive too fast. It still accepts the activity, so the profile shows the app icon in place of our image. The 2-second heartbeat plus the 8-step, 750 ms reclaim burst stripped the images from most sends. With a single sender 3 seconds apart, 1 send in 12 was stripped. With a 15-second heartbeat and no burst, none were, and League's own presence did not take over during the test.

The cadence is now a 15-second heartbeat with the reclaim burst off. The single goroutine, the debounce and the zero-width-space resend stay as decided above. `Client.setActivity` reads Discord's reply and resends, up to three attempts in total, when images we sent are missing from it.

Trade-off: the original 2-second cadence existed because League's presence outlasted a 5-second heartbeat under the old Discord client. With a slow heartbeat, a competing presence stays up until our next send.

That competing presence came back the same day, and it was not sent by the League client through the local Discord pipe. The Riot Client ships Discord's SDK and, while the Riot account is linked to Discord, holds its own connection to Discord's gateway. Unlinking the account closed that connection and the competing presence stopped. We cannot filter it, so the GUI shows a hint while `/lol-chat/v1/is-discord-linked` is true. Raising the send rate is not the answer: it brings the image loss back and only shortens the swap.
