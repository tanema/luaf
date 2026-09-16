local fmt = require("fmt")

local b = { bar = function() end, c = {}, ["dee"] = [===[
whats 
up
Gang
]===] }
local a = {
  foo = "testing",
  other = true,
  blah = b,
  1,
  2,
  3,
  4,
  5,
  tim = nil,
}

fmt.printColor(a)
