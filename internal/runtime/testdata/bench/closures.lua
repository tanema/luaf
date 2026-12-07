local function counter()
  local c = 0
  return function()
    c = c + 1
    return c
  end
end
local total = 0
for i = 1, 20000 do
  local f = counter()
  for j = 1, 10 do
    total = total + f()
  end
end
local function map(t, fn)
  local r = {}
  for i = 1, #t do
    r[i] = fn(t[i])
  end
  return r
end
local arr = {}
for i = 1, 1000 do
  arr[i] = i
end
for i = 1, 100 do
  arr = map(arr, function(v) return v + 1 end)
end
