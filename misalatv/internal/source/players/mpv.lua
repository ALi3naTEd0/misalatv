-- MiSalaTV: tells it which file mpv plays, to keep it in your history.
-- Written by MiSalaTV (Settings -> Players on this computer), which removes
-- it when you turn that off. It writes one small file on this computer and
-- sends nothing anywhere.
local dir = @DIR@
local utils = require "mp.utils"
local file = utils.join_path(dir, "mpv-" .. tostring(utils.getpid()) .. ".json")

local function forget() os.remove(file) end

local function tell()
    local path = mp.get_property("path")
    local v = mp.get_property_native("current-tracks/video")
    if not path or not v or v.albumart or v.image then return forget() end
    if not path:find("^%a[%w+.-]*://") then
        path = utils.join_path(mp.get_property("working-directory", ""), path)
    end
    local p = mp.get_property_native("video-params") or {}
    local a = mp.get_property_native("audio-params") or {}
    local text = utils.format_json({
        file = path,
        title = mp.get_property("metadata/by-key/title", ""),
        pos = mp.get_property_number("time-pos", 0),
        length = mp.get_property_number("duration", 0),
        paused = mp.get_property_bool("pause", false),
        codec = mp.get_property("video-format", ""),
        w = p.w or 0, h = p.h or 0, gamma = p.gamma or "", dovi = v["dolby-vision-profile"] or 0,
        audio = mp.get_property("audio-codec-name", ""), channels = a["channel-count"] or 0,
    })
    local f = io.open(file .. ".part", "w")
    if not f or not text then return end
    f:write(text)
    f:close()
    if not os.rename(file .. ".part", file) then -- Windows does not replace
        os.remove(file)
        os.rename(file .. ".part", file)
    end
end

mp.add_periodic_timer(3, tell)
mp.observe_property("pause", "bool", tell)
mp.register_event("file-loaded", tell)
mp.register_event("end-file", forget)
mp.register_event("shutdown", forget)
