local ansi = require("term.ansi")

local full_colormap = {
  ["nil"] = ansi.blue,
  string = ansi.yellow,
  punctuation = function(...) return ansi.green(ansi.bright(...)) end,
  ident = ansi.red,
  boolean = ansi.green,
  number = ansi.cyan,
  misc = ansi.magenta,
}

local noop = function(v) return v end

local no_colormap = {
  ["nil"] = noop,
  string = noop,
  punctuation = noop,
  ident = noop,
  boolean = noop,
  number = noop,
  misc = noop,
}

local function wrapPunct(str, pre, post, fmt) return fmt.punctuation(pre) .. str .. fmt.punctuation(post) end

local function formatString(str, indent, fmt)
  if str:match("\n") then
    local content = ""
    for line in str:gmatch("[^\r\n]+") do
      content = content .. string.rep(" ", indent + 2) .. line .. "\n"
    end
    return wrapPunct(content .. string.rep(" ", indent), "[[", "]]", fmt)
  else
    return fmt.string(string.format("%q", str))
  end
end

local function formatTblParts(arrayParts, mapParts, indent, fmt)
  local contents = ""
  if #arrayParts > 0 then contents = contents .. "\n" .. table.concat(arrayParts, fmt.punctuation(",\n")) end
  if #mapParts > 0 then contents = contents .. "\n" .. table.concat(mapParts, fmt.punctuation(",\n")) end
  if #contents == 0 then return fmt.punctuation("{}") end

  return wrapPunct(contents .. "\n" .. string.rep(" ", indent), "{", "}", fmt)
end

local function dumpPretty(obj, indent, fmt, circular)
  local valType = type(obj)
  if valType == "table" then
    local arrayParts, mapParts = {}, {}
    circular[tostring(obj)] = true
    for k, v in pairs(obj) do
      if not circular[tostring(v)] then
        if type(k) == "number" then
          table.insert(arrayParts, string.rep(" ", indent + 2) .. dumpPretty(v, indent + 2, fmt, circular))
        else
          local key
          if type(k) == "string" and k:match("^[a-zA-Z_][a-zA-Z0-9_]*$") then
            key = fmt.ident(k)
          else
            key = wrapPunct(dumpPretty(k, 0, fmt, circular), "[", "]", fmt)
          end
          local val = dumpPretty(v, indent + 2, fmt, circular)
          local content = string.rep(" ", indent + 2) .. key .. fmt.punctuation(" = ") .. val
          table.insert(mapParts, content)
        end
      end
    end
    circular[tostring(obj)] = false
    return formatTblParts(arrayParts, mapParts, indent, fmt)
  elseif valType == "nil" or valType == "boolean" or valType == "number" then
    return fmt[valType](tostring(obj))
  elseif valType == "string" then
    return formatString(obj, indent, fmt)
  else
    return fmt.misc(tostring(obj))
  end
end

return {
  print = function(data) io.stderr:write(dumpPretty(data, 0, no_colormap, {}) .. "\n") end,
  printColor = function(data) io.stderr:write(dumpPretty(data, 0, full_colormap, {}) .. "\n") end,
}
