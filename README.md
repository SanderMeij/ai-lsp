# AI LSP

A simple example Language Server Protocol (LSP) server written in Go.

## Features
- Initialize/Initialized
- Hover
- Completion (includes `exampleFunction` and `testCompletion`)

## How to use with Neovim (`nvim-lspconfig`)

To use this LSP server in Neovim, follow these steps:

1. **Build the server:**
   Ensure you have Go installed, then build the executable:
   ```bash
   go build -o ai-lsp main.go
   ```

2. **Configure Neovim:**
   Add the following Lua configuration to your `init.lua` (or `init.vim` wrapped in `lua << EOF ... EOF`):

   ```lua
   local lspconfig = require('lspconfig')
   local configs = require('lspconfig.configs')

   -- Check if the config is already defined (to avoid errors on reload)
   if not configs.example_lsp then
     configs.example_lsp = {
       default_config = {
         -- Path to the compiled executable
         cmd = { '/path/to/ai-lsp' },
         filetypes = { '*' }, -- Adjust to your preferred filetypes
         root_dir = function(fname)
           return lspconfig.util.find_git_ancestor(fname) or vim.loop.os_homedir()
         end,
         settings = {},
       },
     }
   end

   lspconfig.example_lsp.setup{}
   ```
   *Replace `/path/to/ai-lsp` with the actual absolute path to the binary you built in step 1.*

3. **Verify:**
   Open a file of the specified `filetype` (e.g., a `.md` file) and check `:LspInfo` to see if `example_lsp` is attached.

## Development
You can run the server directly using `just`:
```bash
just run
```
