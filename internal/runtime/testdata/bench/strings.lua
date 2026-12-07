local parts = {}
for i = 1, 30000 do
  parts[#parts + 1] = "item" .. i .. ":" .. (i * 2)
end
local s = table.concat(parts, ",")
local n = 0
for w in string.gmatch(s, "item(%d+)") do
  n = n + 1
end
local f = {}
for i = 1, 20000 do
  f[#f + 1] = string.format("%d-%s-%5.2f", i, "x", i / 3)
end
local acc = ""
for i = 1, 2000 do
  acc = acc .. "x"
end
