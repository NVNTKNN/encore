#!/bin/sh
# Start this once: Encore opens at power-on. Start it again: the NextUI menu does.
hook="$USERDATA_PATH/.hooks/boot.d/encore.sync.sh"
if [ -f "$hook" ]; then
	rm -f "$hook"
	say="Power-on opens NextUI again"
else
	mkdir -p "$(dirname "$hook")"
	cat >"$hook" <<'END'
#!/bin/sh
encore="$SDCARD_PATH/Tools/tg5040/Encore.pak/launch.sh"
[ -f "$encore" ] && "$encore"
END
	chmod +x "$hook"
	say="Encore now opens at power-on"
fi
sync
show2.elf --mode=simple --image="$SDCARD_PATH/.system/res/logo.png" --text="$say" --timeout=3
