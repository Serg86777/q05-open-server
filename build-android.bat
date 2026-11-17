@echo off
setlocal
cd /d "%~dp0"
set "TARGET=%~1"
if not defined TARGET set "TARGET=all"
if /i "%TARGET%"=="all" goto all
if /i "%TARGET%"=="link" goto link
if /i "%TARGET%"=="net" goto net
echo Usage: %~nx0 [all^|link^|net] >&2
exit /b 2
:all
py -3 apk\build_apk.py
if errorlevel 1 exit /b 1
py -3 apk-net\build_apk.py
exit /b %errorlevel%
:link
py -3 apk\build_apk.py
exit /b %errorlevel%
:net
py -3 apk-net\build_apk.py
exit /b %errorlevel%
