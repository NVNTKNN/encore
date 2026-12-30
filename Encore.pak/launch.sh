#!/bin/sh
# Shows one game at a time. Start leaves this loop and opens the normal NextUI menu.
cd "$(dirname "$0")" || exit 0
killall -9 show2.elf 2>/dev/null # after an update of NextUI its "Installing..." is still drawing

while :; do
	governor.sh auto
	rm -f /tmp/next
	./pick >"$LOGS_PATH/pick.txt" 2>&1
	rc=$?

	if [ $rc -eq 3 ]; then
		killall -TERM keymon.elf batmon.elf audiomon.elf
		rm -f /tmp/nextui_exec
		poweroff_next
		exit 0
	fi
	# Anything but "play" (including a crash) falls through to the normal menu.
	[ $rc -eq 0 ] && [ -f /tmp/next ] || break

	governor.sh performance
	(eval "$(cat /tmp/next)")
	gametimectl.elf stop_all
	rm -f /tmp/next

	[ -f /tmp/poweroff ] && { poweroff_next; exit 0; }
	[ -f /tmp/reboot ] && { reboot_next; exit 0; }
	# Menu+Select inside a game asks for NextUI's game switcher.
	[ -f "$SHARED_USERDATA_PATH/.minui/game_switcher.txt" ] && break
done
rm -f /tmp/next
exit 0
