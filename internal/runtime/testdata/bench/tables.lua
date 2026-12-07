local t = {}
for i = 1, 200000 do
  t[i] = i
end
local s = 0
for i = 1, #t do
  s = s + t[i]
end
local h = {}
for i = 1, 100000 do
  h["k" .. (i % 1000)] = i
end
for k, v in pairs(h) do
  s = s + v
end
for _, v in ipairs(t) do
  s = s + v
end
local pts = {}
for i = 1, 50000 do
  pts[#pts + 1] = { x = i, y = i * 2 }
end
for _, p in ipairs(pts) do
  s = s + p.x + p.y
end
