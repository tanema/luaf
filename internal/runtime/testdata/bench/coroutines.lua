local function gen(n)
  return coroutine.wrap(function()
    for i = 1, n do
      coroutine.yield(i)
    end
  end)
end
local s = 0
for v in gen(200000) do
  s = s + v
end
for i = 1, 2000 do
  local g = gen(10)
  for v in g do
    s = s + v
  end
end
