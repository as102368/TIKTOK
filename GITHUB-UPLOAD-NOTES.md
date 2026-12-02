# GitHub source upload

This repository contains the TikTok Matrix Go application source, web assets, documentation, tests, licenses, and Clash Verge source text. Runtime executables and private account data are excluded.

The following 29 binary assets in the vendored Clash Verge source snapshot are omitted from this GitHub upload because the connector could not transfer its large font resource. They remain in the local complete project archive. To build the standalone upstream Clash Verge client, restore these assets from the original v2.5.10 source at https://github.com/clash-verge-rev/clash-verge-rev/tree/v2.5.10 . They are not used to compile this repository's Go desktop application.

| Path | Git blob SHA-1 |
| --- | --- |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/assets/fonts/SF-Pro.ttf | 1e8aa633136451661b19c84f802a51bbf80478d8 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/128x128.png | b8ad9fb7d97ae26ad38899ea8bb98fe58b97f132 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/128x128@2x.png | 412993ed93ca46a5d71c0af14439d09bfdff1940 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/32x32.png | cee2506a586827b85df8cdf8485af35386073938 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/Assets.car | 8a686fca63f97306a8b3b3fd4860a1ea272e78fe |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/Square107x107Logo.png | 54f75e5a4b14b2c2fbe5dab8fa552ce4cd43353c |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/Square142x142Logo.png | f31ebfa15c8eaa04948a572dc789221c084831ef |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/Square150x150Logo.png | cdc4839a9a7ac413ff971ff41e41f7a0c43f6612 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/Square284x284Logo.png | 4d4c1fa32627b07098e7f30194aabb775025b167 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/Square30x30Logo.png | 6fd7c3450edcde546eff6b5f025f431d06923a79 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/Square310x310Logo.png | a4a2765c4dc8c12767e8f451718f3c9a3e7b03e6 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/Square44x44Logo.png | b7aae8bd21cb4dace7b1de436d794f106b3319ff |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/Square71x71Logo.png | 14b244bbe5a6a79092961af0c5debeee7d411c01 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/Square89x89Logo.png | a3aea096e10d0c1f43634cbf8abb07735f406131 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/StoreLogo.png | 6e4c0369beed36db0d09716fa9ffc4492da5dd2f |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/icon.icns | 92bb44c0960919bd3a34571d81e2ba8ec03d0779 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/icon.ico | 955101740e01e836e0f4fe4adf3fc6d3bf654c1a |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/icon.png | 45978f596f59c94b97551bcfcad061ae11a32d4d |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/tray-icon-mono.ico | affcde5c7dbc0724721fc6c44afb1dc705a05158 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/tray-icon-sys-mono-new.ico | 34735d23c03212917b29125865242419a99c33b9 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/tray-icon-sys-mono.ico | 0f6d8063232c5b3bc01cf85ddf23a327eff5ade1 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/tray-icon-sys.ico | 653a3adc1c901cf55d1029fa370cb64334a1916b |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/tray-icon-tun-mono-new.ico | 0f16515bd6cb583f7390c0e8bb88fc25280c17d5 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/tray-icon-tun-mono.ico | c95d1e04719be179bcc084d2382ddf6380199447 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/tray-icon-tun.ico | 6ecbed17f7e829f40b043da0f56783067a30444b |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/icons/tray-icon.ico | 955101740e01e836e0f4fe4adf3fc6d3bf654c1a |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src-tauri/images/background.png | 398a8eb60a48f22a68310ef0dca98c7adbcc3376 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src/assets/fonts/Twemoji.Mozilla.ttf | ac8ee3bd4c630efb9a23c558757500dac89acfb4 |
| third_party/clash-verge-complete/clash-verge-rev-clash-verge-rev-d211cdf/src/assets/image/logo.ico | 955101740e01e836e0f4fe4adf3fc6d3bf654c1a |
