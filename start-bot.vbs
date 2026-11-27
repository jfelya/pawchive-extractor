' Starts PawchiveBot in the notification area with no console window.
' Double-click it, or point a Startup shortcut at it.
Set fso = CreateObject("Scripting.FileSystemObject")
dir = fso.GetParentFolderName(WScript.ScriptFullName)
Set sh = CreateObject("WScript.Shell")
sh.CurrentDirectory = dir
sh.Run """" & dir & "\PawchiveBot.exe"" -tray", 0, False
