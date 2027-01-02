# Web interface

[← Back to the README](../README.md)

Follow and control Reforge from a browser, on the PC itself or on your phone. It is built into the program: there is nothing else to install.

- **During any conversion**, it is available at `http://localhost:8300`. The terminal shows the address, and both stay in step. After the run it stays open until you press `Esc` in the terminal, so you can start the next folders from the browser.
- **As a permanent server**, with `reforge.exe serve`: Reforge waits for you to start conversions from the browser.

```bash
reforge.exe serve                             # This PC only
reforge.exe serve --addr 0.0.0.0:8300 --open  # Your whole network, protected by a PIN
```

The same pages adapt to a phone, a tablet and a PC. On a phone the menu is at the bottom of the screen, under your thumb; on a wider screen it is on the left, and **Collapse menu** reduces it to its icons. Language (English or French) and theme (light, dark, or the one of your device) are in **Settings**. The pages load nothing from the internet.

While a run is in progress, a small bar with its progress and a pause button stays visible on every page. If the PC stops answering, the page says so, dims what it last knew, and connects again by itself.

> The screenshots show demo data. File names, sizes and savings are made up.

## Live

The time left, and one bar for the whole run: what is converted, the space saved, what is in progress and what waits. Below it, each file being converted, and the queue.

- **Pause** and **Resume** act at once. If the run is paused because someone uses the PC, **Keep going anyway** continues it.
- **Stop** asks how: finish the current files first, or stop right now. The second one loses work, so keep the button pressed for a second.
- **Queue**: every folder with its files. The first folder is open; **Expand all** and **Collapse all** open or close the others, and your choice stays while the list updates. Remove a file, a folder or a whole run. **Undo** appears for a few seconds. On a phone, you can also swipe a file to the left.
- **While the PC is in use**: **Quiet** slows down, **Pause** waits, **Full speed** changes nothing.
- When nothing runs, the page shows the latest run and the folders you used last, ready to be converted again.

![Live page](../assets/webui-live.png)

## Convert

Tick folders on the drives of the PC, or take one of the recent folders, then choose the format and the quality. Everything else is under **More options**. If a conversion is running, the folders wait for their turn. **Simulate** shows what would be done without converting anything.

![Convert page](../assets/webui-new-run.png)

### After a restart

The current run and the waiting ones are saved in `pending_runs.json`, next to `reforge.json`. If the PC or Reforge restarts, they continue when you start `reforge.exe serve` again, or after the folders you convert in the terminal. Files that are already done are not converted again; the file that was interrupted starts over. Reforge waits up to 5 minutes for a drive that is not there yet.

- To drop them, stop the run right now or remove them from the queue.
- Reforge does not start with Windows by itself.
- `--non-interactive` runs neither save nor continue this queue.

## History

Every run, with the space saved per folder, and the codec, quality score and size of each file.

![History page](../assets/webui-runs.png)

## Stats

Total space saved, sizes before and after for H.265 and AV1, savings per day, results and source formats, for one drive or all of them. Touch a bar of a chart for its details. `reforge.exe dashboard` makes a similar page as a single HTML file.

![Stats page](../assets/webui-dashboard.png)

## Originals

The converted videos whose new file is still in `REFORGED`, the largest first. Select some, or all with **Select all**, and choose **Replace**: the original goes to the Recycle Bin, and the new file moves into its folder with the same name (`beach.avi` becomes `beach.mp4`). Nothing happens to the others, and no original is ever deleted for good.

When a run ends, the **Live** page offers to replace the originals of that run and shows the quality of the new files. **Replace all…** goes straight to the confirmation, **Choose** opens the list. The offer stays, also after a restart, until it is done or you choose **Not now**. **History** has the same buttons for each run.

- **Quality**: a green VMAF score, an SSIM score, or **Not measured**. Many conversions have no score; watch those copies before you tick them. The list can show only one kind.
- **All or nothing**: if a step fails, for example because a video is open in a player, everything is put back and the page tells why. A file that already has the new name is never overwritten.
- **Same name**: if the original is an `.mp4` too, it is called `beach (original).mp4` in the Recycle Bin, so that you can restore it next to the new file.
- **Original already gone**: if you removed the original earlier, only the new file moves into its folder.
- **Later runs** recognize the new files and do not convert them again. Use `--bypass` to do it anyway.
- **Only move to the Recycle Bin**, in the confirmation, leaves the new files in `REFORGED`.
- **Not offered**: originals that changed since the conversion, whose copy was moved, changed or deleted, or whose VMAF is below `min_vmaf`. The page shows how many.
- **Before each move**, Reforge checks both files again: the copy must be readable and as long as the original. If not, the original stays, with the reason.
- **Recycle Bin**: the space is free once you empty it; until then you can restore the files. An original stays in place if its drive has no Recycle Bin (network drives, USB sticks, or a bin that is turned off) or if the bin has no room for it, because Windows would then delete files for good. On Linux, the files go to the trash of the desktop.
- **PIN**: a device on a network without PIN can see this page, but has to enter the PIN once to move files. The PC itself does not. Each move is written to the log file.

![Originals page](../assets/webui-originals.png)

### Duplicates

Reforge converts identical videos only once. When a run finds some, the **Live** page offers to remove the extra ones at the end, and **Originals** links to the same list, also after a restart. Each group shows the video that stays, then the ones that can go. Select those you do not need and choose **Remove**.

- **Do it before you replace the originals.** Once a video has been replaced by its converted file, its duplicates can no longer be compared with it, so they stay.
- **Full comparison**: every byte of both videos is read before one leaves. **Stop** ends it, and the videos not yet removed stay.
- **One always stays**: the first one that Reforge met, which is the one it converted. Two names of the same file (links) are not duplicates.
- **Recycle Bin only**, as for the originals. Network drives and most USB sticks have none, so their duplicates stay in place.
- **Not found**: duplicates on two different drives, and videos skipped for their format (already AV1, Dolby Vision, or H.265 when H.265 is chosen), because Reforge does not read their content.

## Settings

Edit the defaults of [`reforge.json`](CONFIGURATION.md). **Test this PC** measures your encoders in about 30 seconds and suggests settings. Changes apply when you press **Save**.

Before the first conversion in a format, the page measures how many files your graphics card converts at once (about 20 seconds). To choose the number yourself, set **Files at once**.

![Settings page](../assets/webui-settings.png)

## On your phone

<img src="../assets/webui-mobile.png" alt="Live, Convert and Originals pages on a phone" width="760">

To open Reforge like an app, add the page to the home screen: **Share**, then **Add to Home Screen** on an iPhone, or the menu of the browser on Android.

By default, only the PC itself can open the pages. To open them to your network, set `web.listen_addr` to `0.0.0.0:8300` in `reforge.json`, or pass `--web-addr 0.0.0.0:8300` (`--addr` with `serve`). Then open `http://<address of the PC>:8300` on the phone and enter the PIN.

- **PIN**: when the address is open to the network and no token is set, Reforge creates a PIN, saves it as `web.auth_token` and shows it next to the address in the terminal. Set `web.auth_token` yourself to choose your own; prefer a long one.
- **No PIN on networks you trust**: two boxes in **Settings**, off by default and applied as soon as you save.
  - **No PIN through Tailscale** (`web.no_pin_tailscale`)
  - **No PIN on this PC and its local network** (`web.no_pin_local`). Leave it off on a laptop used on public Wi-Fi, or if a reverse proxy that does not send `X-Forwarded-For` publishes Reforge.

  Any device on a network you tick can control Reforge and browse the folders of the PC. Replacing originals and changing the PIN still need the PIN, except on the PC itself. The PIN is still asked from other networks, through a proxy that names its visitor, and under a public domain name.
- **Reverse proxy**: set `web.auth_token` even if the proxy runs on the same machine. Without a token, Reforge only answers to `localhost` and IP addresses, not to host names.
- Several different wrong PINs from one address lock that address for 1 to 15 minutes. Requests sent by other web sites are refused.
- The connection is plain HTTP: outside a trusted network, use a reverse proxy with HTTPS.

### Phone notifications

Reforge can tell your phone when a run finishes, stops, loses the graphics card or waits because the drive is full. It is off by default.

1. Install the free [ntfy](https://ntfy.sh) app (Android or iPhone). No account is needed.
2. In **Settings**, tick **Tell me when a run finishes, stops or loses the graphics card**. Reforge fills in a secret channel.
3. Subscribe to that channel in the app. On Android, **Open the channel in the ntfy app** does it for you.
4. Press **Send a test**, then save.

- The PC sends the messages out to the ntfy server. Nothing on the PC has to be reachable from the internet.
- Anyone who knows the channel name can read the messages, so keep it secret. To change it, type another name, or empty the field and tick the box again for a new one.
- Messages hold only counts, sizes and durations, never names of videos or folders. The public server keeps them for about 12 hours so that a phone that was offline still gets them.
- To avoid the public server, run [your own](https://docs.ntfy.sh/install/) and set `notify.server` in `reforge.json`.
- No message can be sent when the PC loses power or Reforge crashes. Without internet, Reforge tries again for about 12 minutes.

### Behind a reverse proxy

It works behind Nginx, Nginx Proxy Manager, Caddy and Traefik: live updates are sent unbuffered (`X-Accel-Buffering: no`) and pages are compressed with gzip.
