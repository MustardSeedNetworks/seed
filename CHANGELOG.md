# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/), and this project adheres to
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.312.0](https://github.com/MustardSeedNetworks/seed/compare/v0.311.0...v0.312.0) (2027-01-02)


### ⚠ BREAKING CHANGES

* **dhcp:** the known DHCP servers have to be entered again. In the API, knownServers is a list of objects with address and hardwareAddresses.
* **api:** tracing a path takes the operator role, as the other probes of a named host do. So does a discovery scan that sets the port scan's intensity, ports or timing. A script that does either needs a token with the operator scope.
* **config:** a seed.json that somebody wrote by hand without a version line is no longer read. Seed names the line to add.

### Features

* **api:** watch the interfaces that the settings name ([#4811](https://github.com/MustardSeedNetworks/seed/issues/4811)) ([5091902](https://github.com/MustardSeedNetworks/seed/commit/50919020d8a37b6d83097751c40e4109b43bf264))
* **config:** leave files that a later Seed saved as they are, and take roots 0.82.0 ([#4820](https://github.com/MustardSeedNetworks/seed/issues/4820)) ([356cf1e](https://github.com/MustardSeedNetworks/seed/commit/356cf1e14d7304f9d5779b6e9984da5f400213c7))
* **dhcp:** tell known DHCP servers apart by MAC address ([#4844](https://github.com/MustardSeedNetworks/seed/issues/4844)) ([65967a6](https://github.com/MustardSeedNetworks/seed/commit/65967a6bf38bcb9715433b4179bdcc2d9d096c1e))
* **packaging:** bring iperf3 in every Linux and macOS package ([#4836](https://github.com/MustardSeedNetworks/seed/issues/4836)) ([d9226de](https://github.com/MustardSeedNetworks/seed/commit/d9226de6a3883be6cfe7a86768dfeb9dc22fafd7))
* **ui:** choose the interfaces that Seed watches ([#4830](https://github.com/MustardSeedNetworks/seed/issues/4830)) ([4a8a0b8](https://github.com/MustardSeedNetworks/seed/commit/4a8a0b82a84a1e90a6e56411a997e12fb32d4ea3))
* **ui:** turn rogue DHCP detection on in Settings ([#4838](https://github.com/MustardSeedNetworks/seed/issues/4838)) ([3755ac0](https://github.com/MustardSeedNetworks/seed/commit/3755ac02c0334283af3a0f0cb5b8ac8f65749e4a))


### Bug Fixes

* **api:** name the role for starting and stopping rogue DHCP detection ([#4822](https://github.com/MustardSeedNetworks/seed/issues/4822)) ([596183d](https://github.com/MustardSeedNetworks/seed/commit/596183da027c8412d345f423a3bcd8f87d591a64))
* **api:** tracing a path takes the operator role ([#4829](https://github.com/MustardSeedNetworks/seed/issues/4829)) ([1f5b7c4](https://github.com/MustardSeedNetworks/seed/commit/1f5b7c4a0d85a573c985a40107f2d1e22113e584))
* **cli:** remove the setup code once seed setup made the account ([#4818](https://github.com/MustardSeedNetworks/seed/issues/4818)) ([a7a9d73](https://github.com/MustardSeedNetworks/seed/commit/a7a9d733eef7d900eb59a73437d8e66a6cebdd7f))
* **cli:** say after a restore that this computer has no license ([#4840](https://github.com/MustardSeedNetworks/seed/issues/4840)) ([dc36d1b](https://github.com/MustardSeedNetworks/seed/commit/dc36d1b0c49f60414f5730af2759a5972e27cb35))
* **dhcp:** keep looking for rogue servers after an interface change ([#4834](https://github.com/MustardSeedNetworks/seed/issues/4834)) ([bd45488](https://github.com/MustardSeedNetworks/seed/commit/bd45488eacec269b050ecb0d2008da000a1d800f))
* **network:** let Automatic take an approved interface first ([#4827](https://github.com/MustardSeedNetworks/seed/issues/4827)) ([1b840f1](https://github.com/MustardSeedNetworks/seed/commit/1b840f193ca5dc548331af0ef8da0fe591e21cdc))
* **polling:** say that the devices are only kept without a license ([#4810](https://github.com/MustardSeedNetworks/seed/issues/4810)) ([7d7cd3a](https://github.com/MustardSeedNetworks/seed/commit/7d7cd3ac6dc53e5d67417da2c0b36f4eca090bce))


### Code Refactoring

* **iperf:** drop the iperf3 that was never embedded ([#4826](https://github.com/MustardSeedNetworks/seed/issues/4826)) ([9b66a2d](https://github.com/MustardSeedNetworks/seed/commit/9b66a2df6f7272d67755852aa3c470991153a23c))


### Miscellaneous

* name the test helpers as the reachability check expects ([#4832](https://github.com/MustardSeedNetworks/seed/issues/4832)) ([46aaabb](https://github.com/MustardSeedNetworks/seed/commit/46aaabb42f79b5bea1ff863ae8f7d8548d1e990f))

## [0.311.0](https://github.com/MustardSeedNetworks/seed/compare/v0.310.0...v0.311.0) (2026-12-27)


### ⚠ BREAKING CHANGES

* **cli:** `sudo seed` on an installed Linux service and `sudo ./seed` in a checkout are refused. Start the service, or run Seed as the account that owns its files. A binary built from source gets its capabilities once with `sudo setcap cap_net_raw,cap_net_admin=+ep ./seed`.
* **auth:** API tokens made without a role limit (possible up to 0.306.0) no longer work. The list under Settings shows them as "None". Create a new one and revoke the old one.
* **wifi:** the settings SEED_WIFI_MONITOR_IFACE and SEED_WIFI_MONITOR_AUTO are gone. Start and stop the capture on the Wi-Fi page. On macOS and Windows there is no Wi-Fi capture until seed#4575.
* **update:** start an update only if it can be undone, and take roots 0.80.0 ([#4719](https://github.com/MustardSeedNetworks/seed/issues/4719))

### Features

* **cli:** say why the service stopped ([#4778](https://github.com/MustardSeedNetworks/seed/issues/4778)) ([17ded37](https://github.com/MustardSeedNetworks/seed/commit/17ded37012f7a7e91ae41b371bff1a25b3409de8))
* **discovery:** ask IPv6 neighbours whether they are still there ([#4723](https://github.com/MustardSeedNetworks/seed/issues/4723)) ([36552a5](https://github.com/MustardSeedNetworks/seed/commit/36552a5844c0f93259386e4e756f7ded8990baa1))
* **discovery:** keep how a device was heard, and ask stored ones first ([#4720](https://github.com/MustardSeedNetworks/seed/issues/4720)) ([19300e7](https://github.com/MustardSeedNetworks/seed/commit/19300e7aef837fba10efca22ecde6cd8cbaf147f))
* **discovery:** remember the IPv6 addresses of a device and ask them ([#4738](https://github.com/MustardSeedNetworks/seed/issues/4738)) ([e6e8e01](https://github.com/MustardSeedNetworks/seed/commit/e6e8e0148129e4fa50a9a96d456d5e29ff225d0e))
* **license:** say why a license or a trial is refused ([#4765](https://github.com/MustardSeedNetworks/seed/issues/4765)) ([96e8d0c](https://github.com/MustardSeedNetworks/seed/commit/96e8d0c1f70d5ad65441a19be6622b81277f7055))
* **polling:** act on resting targets from the target list ([#4800](https://github.com/MustardSeedNetworks/seed/issues/4800)) ([cf22ef3](https://github.com/MustardSeedNetworks/seed/commit/cf22ef38bee0fcb2fabda56c54efd67b5a93981d))
* **reports:** show at each schedule how its last report went, and raise an alert when it failed ([#4766](https://github.com/MustardSeedNetworks/seed/issues/4766)) ([5a6234b](https://github.com/MustardSeedNetworks/seed/commit/5a6234b085c874bb893762f9932cf8b4ac296b74))
* **reports:** write the reports in the language of the page ([#4752](https://github.com/MustardSeedNetworks/seed/issues/4752)) ([5e98b62](https://github.com/MustardSeedNetworks/seed/commit/5e98b62b34237e69d5f09d3a972d03120331a5b7))
* **ui:** let Seed pick the interface, and show which one it waits for ([#4728](https://github.com/MustardSeedNetworks/seed/issues/4728)) ([e6f4441](https://github.com/MustardSeedNetworks/seed/commit/e6f44410a460f84e9ba73949ece818df28325051))
* **update:** start an update only if it can be undone, and take roots 0.80.0 ([#4719](https://github.com/MustardSeedNetworks/seed/issues/4719)) ([9884056](https://github.com/MustardSeedNetworks/seed/commit/9884056f60ed76f5977e768f741d981c45c3bad6))
* **wifi:** capture only on a Wi-Fi card that is not connected ([#4807](https://github.com/MustardSeedNetworks/seed/issues/4807)) ([be4c863](https://github.com/MustardSeedNetworks/seed/commit/be4c86397344129fac2af6f6a0d26ff4e37d310a))
* **wifi:** change channel while capturing ([#4721](https://github.com/MustardSeedNetworks/seed/issues/4721)) ([876d98f](https://github.com/MustardSeedNetworks/seed/commit/876d98fc71018abbc28014153c41b5d73810ce97))
* **wifi:** end a capture when something else switches the card on ([#4815](https://github.com/MustardSeedNetworks/seed/issues/4815)) ([a2d7d43](https://github.com/MustardSeedNetworks/seed/commit/a2d7d43e52e63d4e3bfbf494b3a6221d94cb7c06))
* **wifi:** keep a capture on across restarts, safely ([#4726](https://github.com/MustardSeedNetworks/seed/issues/4726)) ([408cf8b](https://github.com/MustardSeedNetworks/seed/commit/408cf8b6f7f3e257814e0cb30a82bbe0030d075e))
* **wifi:** start and stop the Wi-Fi capture on the Wi-Fi page ([#4727](https://github.com/MustardSeedNetworks/seed/issues/4727)) ([9deb811](https://github.com/MustardSeedNetworks/seed/commit/9deb81110a15ec568840f63f6d8fefb04e5f46e2))


### Bug Fixes

* **auth:** an API token has to name a role ([#4767](https://github.com/MustardSeedNetworks/seed/issues/4767)) ([d0fe94a](https://github.com/MustardSeedNetworks/seed/commit/d0fe94a2883112ecf49f56a407b03b2f537d8459))
* **autotest:** print the result sheet in the language of the page ([#4758](https://github.com/MustardSeedNetworks/seed/issues/4758)) ([3d4590f](https://github.com/MustardSeedNetworks/seed/commit/3d4590f666d092acfdb8d81364ab81bbdfa9beb9))
* **cli:** install-ca names the certificate that Seed serves ([#4812](https://github.com/MustardSeedNetworks/seed/issues/4812)) ([3d0e4fc](https://github.com/MustardSeedNetworks/seed/commit/3d0e4fcdec62b4fcae32559d065614e60641ca06))
* **cli:** keep seed logs -f complete when the log rotates ([#4705](https://github.com/MustardSeedNetworks/seed/issues/4705)) ([63dba7c](https://github.com/MustardSeedNetworks/seed/commit/63dba7cd1ae48d884e1931de117f96c5dc76fac3))
* **cli:** run commands on the install's files as the service account ([#4784](https://github.com/MustardSeedNetworks/seed/issues/4784)) ([2b337c3](https://github.com/MustardSeedNetworks/seed/commit/2b337c334d9c5bd5153199a9821db784dfd12f0c))
* **cli:** work with the settings the Windows service was given ([#4801](https://github.com/MustardSeedNetworks/seed/issues/4801)) ([95b2950](https://github.com/MustardSeedNetworks/seed/commit/95b29506bcf6833bdb110345ec5cbb0fd72daed2))
* **config:** keep values from the environment out of the settings file ([#4772](https://github.com/MustardSeedNetworks/seed/issues/4772)) ([a89db9a](https://github.com/MustardSeedNetworks/seed/commit/a89db9a8964303015d298bf27d249a64d209ce08))
* **config:** leave an unset interface choice out of the settings file ([#4817](https://github.com/MustardSeedNetworks/seed/issues/4817)) ([520f3f2](https://github.com/MustardSeedNetworks/seed/commit/520f3f220838b74519b69f59722cbeada6a28cda))
* **config:** use the seed.json that --config names, not the installed settings file ([#4730](https://github.com/MustardSeedNetworks/seed/issues/4730)) ([013b91c](https://github.com/MustardSeedNetworks/seed/commit/013b91c487b0668cb5e24b2be5bc1a56cfd7df5a))
* **deps:** build iperf3 3.22.2 for the Linux archives ([#4737](https://github.com/MustardSeedNetworks/seed/issues/4737)) ([996dec0](https://github.com/MustardSeedNetworks/seed/commit/996dec07b56d6eb5e203052be26c56ece9022309))
* **dhcp:** measure how long this computer's DHCP exchange takes ([#4802](https://github.com/MustardSeedNetworks/seed/issues/4802)) ([bd140ac](https://github.com/MustardSeedNetworks/seed/commit/bd140acb5280d7fd224af3344f0f70446bf3b9a6))
* **diagnostics:** show times under a millisecond ([#4733](https://github.com/MustardSeedNetworks/seed/issues/4733)) ([0fe5da9](https://github.com/MustardSeedNetworks/seed/commit/0fe5da9a1b02d857840a8e34c0af2aa6f67821e2))
* **discovery:** count a ping only if the device asked answered it ([#4760](https://github.com/MustardSeedNetworks/seed/issues/4760)) ([e3a2479](https://github.com/MustardSeedNetworks/seed/commit/e3a2479fe4add59dbaed7d7141058ea3f2de685b))
* **discovery:** count an IPv6 neighbour only if it was heard lately ([#4770](https://github.com/MustardSeedNetworks/seed/issues/4770)) ([ab4dc07](https://github.com/MustardSeedNetworks/seed/commit/ab4dc0743d500a8ec30653306edf22088bd12af3))
* **discovery:** guess the operating system by ping on Windows too ([#4714](https://github.com/MustardSeedNetworks/seed/issues/4714)) ([895f0fd](https://github.com/MustardSeedNetworks/seed/commit/895f0fd9c20b9f4b0d45eb028312a8ab3cc9517e))
* **discovery:** hear multicast from the same computer on Windows ([#4709](https://github.com/MustardSeedNetworks/seed/issues/4709)) ([4546271](https://github.com/MustardSeedNetworks/seed/commit/45462712bc8f6c1a7ca65c76960d4d9acd94f521))
* **discovery:** keep devices with the same address at two sites apart ([#4805](https://github.com/MustardSeedNetworks/seed/issues/4805)) ([be92d63](https://github.com/MustardSeedNetworks/seed/commit/be92d633ecfa3703d0bf43e9e79ce5a3198ffe37))
* **discovery:** keep the devices of two networks apart after a change ([#4711](https://github.com/MustardSeedNetworks/seed/issues/4711)) ([7f8c043](https://github.com/MustardSeedNetworks/seed/commit/7f8c043548c0787cb912d362505d504138257c28))
* **discovery:** listen for device names once the interface has its address ([#4766](https://github.com/MustardSeedNetworks/seed/issues/4766)) ([5a6234b](https://github.com/MustardSeedNetworks/seed/commit/5a6234b085c874bb893762f9932cf8b4ac296b74))
* **discovery:** show only the hops that answered this traceroute ([#4776](https://github.com/MustardSeedNetworks/seed/issues/4776)) ([2f3161e](https://github.com/MustardSeedNetworks/seed/commit/2f3161eeb627dd6a7aea386c4231fce5ee17c234))
* **discovery:** start afresh when the same adapter is on another network ([#4763](https://github.com/MustardSeedNetworks/seed/issues/4763)) ([011b657](https://github.com/MustardSeedNetworks/seed/commit/011b657f366afb22ada5a9bfff2446bba5287b04))
* **help:** show commands on Windows as they are typed there ([#4730](https://github.com/MustardSeedNetworks/seed/issues/4730)) ([013b91c](https://github.com/MustardSeedNetworks/seed/commit/013b91c487b0668cb5e24b2be5bc1a56cfd7df5a))
* **i18n:** answer in the language the page shows ([#4748](https://github.com/MustardSeedNetworks/seed/issues/4748)) ([4c6479c](https://github.com/MustardSeedNetworks/seed/commit/4c6479c7bf03c31d63ee5d3fd5ce566512d259d3))
* **iperf:** show each direction's own speed, and what arrived ([#4741](https://github.com/MustardSeedNetworks/seed/issues/4741)) ([8f8e775](https://github.com/MustardSeedNetworks/seed/commit/8f8e775a47f12c788e15b4a345d0803852b5c4c5))
* **macos:** install the apps at the package's version ([#4780](https://github.com/MustardSeedNetworks/seed/issues/4780)) ([9766b5a](https://github.com/MustardSeedNetworks/seed/commit/9766b5a698591fcf43841e0faa706b6a48504a68))
* **netif:** watch the link on Windows and notice a move without it ([#4703](https://github.com/MustardSeedNetworks/seed/issues/4703)) ([0c315fe](https://github.com/MustardSeedNetworks/seed/commit/0c315fe81e8e4975ea8e11048cd777a4ebcebf14))
* **network:** end an address trial at a fixed time ([#4717](https://github.com/MustardSeedNetworks/seed/issues/4717)) ([6df6f80](https://github.com/MustardSeedNetworks/seed/commit/6df6f80d338bcf1fe519ba9ae8ed68e24cf98df9))
* **network:** keep the interface an operator selected across restarts ([#4725](https://github.com/MustardSeedNetworks/seed/issues/4725)) ([90158c8](https://github.com/MustardSeedNetworks/seed/commit/90158c8c5a3a064def18267faab9dc3cdbb9d908))
* **polling:** poll a target that a scan added on its own network only ([#4794](https://github.com/MustardSeedNetworks/seed/issues/4794)) ([4a4d069](https://github.com/MustardSeedNetworks/seed/commit/4a4d069bb181876eb28dde6523cdfc27601de755))
* **polling:** refuse a target address that Seed cannot poll ([#4787](https://github.com/MustardSeedNetworks/seed/issues/4787)) ([ffebf68](https://github.com/MustardSeedNetworks/seed/commit/ffebf688fda5f2da0d378bff9e776824a3971184))
* **reports:** fail a report that panics instead of ending seed ([#4768](https://github.com/MustardSeedNetworks/seed/issues/4768)) ([8fd8322](https://github.com/MustardSeedNetworks/seed/commit/8fd83223a47e6a2bba962774f3f12f9f5aff8a8f))
* **reports:** keep a heading of the summary report with its lines ([#4746](https://github.com/MustardSeedNetworks/seed/issues/4746)) ([2f22aed](https://github.com/MustardSeedNetworks/seed/commit/2f22aed8e89481938f063f6e6df38766dbad1124))
* **reports:** print names in the letters they are written in ([#4746](https://github.com/MustardSeedNetworks/seed/issues/4746)) ([2f22aed](https://github.com/MustardSeedNetworks/seed/commit/2f22aed8e89481938f063f6e6df38766dbad1124))
* **reports:** show long labels in PDF reports in full ([#4752](https://github.com/MustardSeedNetworks/seed/issues/4752)) ([5e98b62](https://github.com/MustardSeedNetworks/seed/commit/5e98b62b34237e69d5f09d3a972d03120331a5b7))
* **service:** recognize the service's configuration however it is written ([#4790](https://github.com/MustardSeedNetworks/seed/issues/4790)) ([aa295ed](https://github.com/MustardSeedNetworks/seed/commit/aa295edbf9215b9e6f46391becf579ab0a46ea73))
* **ui:** say in the language of the page what stopped an AutoTest check ([#4758](https://github.com/MustardSeedNetworks/seed/issues/4758)) ([3d4590f](https://github.com/MustardSeedNetworks/seed/commit/3d4590f666d092acfdb8d81364ab81bbdfa9beb9))
* **ui:** stop showing the last link of an interface that is gone ([#4739](https://github.com/MustardSeedNetworks/seed/issues/4739)) ([41a3beb](https://github.com/MustardSeedNetworks/seed/commit/41a3beb2aed478fcc3db17f17f682036b459388d))
* **update:** say when the updater cannot start, and finish cut-off updates within minutes ([#4774](https://github.com/MustardSeedNetworks/seed/issues/4774)) ([d2247fc](https://github.com/MustardSeedNetworks/seed/commit/d2247fc69c34af6323b4afc89b35e8bd544d8516))
* **wifi:** ask Windows' Wi-Fi interface instead of reading netsh ([#4747](https://github.com/MustardSeedNetworks/seed/issues/4747)) ([6531ad7](https://github.com/MustardSeedNetworks/seed/commit/6531ad7ecf6eeb7b3b9a43e1728c2959e45bf855))
* **wifi:** capture on a monitor interface of Seed's own, and always give the card back ([#4692](https://github.com/MustardSeedNetworks/seed/issues/4692)) ([aae9986](https://github.com/MustardSeedNetworks/seed/commit/aae9986fed973f5b98f90ce1e5d5fcf21ea610d1))


### Tests

* let every package's tests run on Windows ([#4745](https://github.com/MustardSeedNetworks/seed/issues/4745)) ([0ee2736](https://github.com/MustardSeedNetworks/seed/commit/0ee2736c7c8c928afe58747544c17b834e67ad66))
* run the tests that no job ran ([#4803](https://github.com/MustardSeedNetworks/seed/issues/4803)) ([ad295f9](https://github.com/MustardSeedNetworks/seed/commit/ad295f9ebe59a25dafe60a1b6fe6f502e725865c))
* run thirteen more tests on Windows ([#4792](https://github.com/MustardSeedNetworks/seed/issues/4792)) ([0366841](https://github.com/MustardSeedNetworks/seed/commit/03668416c94095437115c0d5e02445dd4870327d))
* **serve:** run the tests of the real program on Windows too ([#4788](https://github.com/MustardSeedNetworks/seed/issues/4788)) ([59379c4](https://github.com/MustardSeedNetworks/seed/commit/59379c4f3bdf9892a665f7c12fcc20d963f05e44))
* **ui:** picture the sign-in and setup screens ([#4715](https://github.com/MustardSeedNetworks/seed/issues/4715)) ([1f2383d](https://github.com/MustardSeedNetworks/seed/commit/1f2383df21d82012024aefdc2e7b2a5ec2f1a948))


### Continuous Integration

* start the nightly run on time and report a night without one ([#4706](https://github.com/MustardSeedNetworks/seed/issues/4706)) ([8e81fb8](https://github.com/MustardSeedNetworks/seed/commit/8e81fb8e31d1df7946685a8212d0875b024daf6b))

## [0.310.0](https://github.com/MustardSeedNetworks/seed/compare/v0.309.0...v0.310.0) (2026-12-26)


### ⚠ BREAKING CHANGES

* **update:** keep the service on its own data directory and take roots 0.79.0 ([#4674](https://github.com/MustardSeedNetworks/seed/issues/4674))

### Features

* **network:** keep a fixed address on Linux ([#4693](https://github.com/MustardSeedNetworks/seed/issues/4693)) ([26c3228](https://github.com/MustardSeedNetworks/seed/commit/26c32280c215848926b9526377be5e1f167f3cca))
* **network:** set addresses on Linux through a root helper ([#4684](https://github.com/MustardSeedNetworks/seed/issues/4684)) ([7db8954](https://github.com/MustardSeedNetworks/seed/commit/7db8954cee10360506de54170adac3fdb5c8967b))
* **ui:** use the shared rail and phone menu ([#4688](https://github.com/MustardSeedNetworks/seed/issues/4688)) ([aae788b](https://github.com/MustardSeedNetworks/seed/commit/aae788bc7bf448ef651972e6fc4821ef28f8003a))
* **update:** keep the service on its own data directory and take roots 0.79.0 ([#4674](https://github.com/MustardSeedNetworks/seed/issues/4674)) ([665c477](https://github.com/MustardSeedNetworks/seed/commit/665c4771fe4ec5979a91d4a59e95d3e2238d6b3e))
* **update:** show which update was undone, why, and what comes next ([#4695](https://github.com/MustardSeedNetworks/seed/issues/4695)) ([ce337e5](https://github.com/MustardSeedNetworks/seed/commit/ce337e5b46da6ce4b57d61705eadb2e6a7e57038))


### Bug Fixes

* **deviceconfig:** say that a device job was stopped, not that the device was unreachable ([#4690](https://github.com/MustardSeedNetworks/seed/issues/4690)) ([cbd8641](https://github.com/MustardSeedNetworks/seed/commit/cbd8641ec4a93dfbedec7f2336dcfa6431533d8a))
* **discovery:** start a scan over when the link comes up ([#4683](https://github.com/MustardSeedNetworks/seed/issues/4683)) ([cfb13f3](https://github.com/MustardSeedNetworks/seed/commit/cfb13f32e4827c80273c0f7b801241485732a755))
* **export:** do not crash when the Wi-Fi adapter has no network ([#4698](https://github.com/MustardSeedNetworks/seed/issues/4698)) ([5721eba](https://github.com/MustardSeedNetworks/seed/commit/5721ebaa8febeacab495b702a3f1085f53a400bd))
* **release:** leave the service as the operator had it after an upgrade ([#4686](https://github.com/MustardSeedNetworks/seed/issues/4686)) ([ead283f](https://github.com/MustardSeedNetworks/seed/commit/ead283f526a25c1e633c2a571ebe1f47350f53f7))
* **release:** remove the helper sockets with the package ([#4700](https://github.com/MustardSeedNetworks/seed/issues/4700)) ([00db1bc](https://github.com/MustardSeedNetworks/seed/commit/00db1bccfb82aa5734a4600a04d80ccf69e1e25e)), closes [#4699](https://github.com/MustardSeedNetworks/seed/issues/4699)
* **security:** close findings on a device's record without a MAC ([#4676](https://github.com/MustardSeedNetworks/seed/issues/4676)) ([6367dd3](https://github.com/MustardSeedNetworks/seed/commit/6367dd304843cc3acc47bfbf153f6c5d443fff71))
* **update:** finish a cut-off update when the config cannot be used ([#4691](https://github.com/MustardSeedNetworks/seed/issues/4691)) ([c43fe35](https://github.com/MustardSeedNetworks/seed/commit/c43fe354f2aeeb3e8f15c9548bcd12be0088d59f))


### Documentation

* **flows:** name the sFlow trademark and test the decoder's fields ([#4682](https://github.com/MustardSeedNetworks/seed/issues/4682)) ([bbea858](https://github.com/MustardSeedNetworks/seed/commit/bbea8580aba75f80cb43b4499a33dfe411413b58))

## [0.309.0](https://github.com/MustardSeedNetworks/seed/compare/v0.308.0...v0.309.0) (2026-12-26)


### ⚠ BREAKING CHANGES

* **network:** on Linux, Seed no longer changes an interface that neither systemd-networkd nor NetworkManager runs, sets no fixed address on one that systemd-networkd runs, and no longer uses dhclient or dhcpcd.
* **network:** requests that change an interface must name it, and the interface must be approved. Leaving and forgetting a Wi-Fi network need the password again, so an API token can no longer do either.
* **discovery:** on Windows, TCP and UDP traces are refused, because Windows does not say which router answered them. On every system, stored path monitor results in which nobody but the destination answered are removed.
* **network:** on Windows, interface approvals made before this version no longer count. An administrator approves each interface once more.

### Features

* **database:** remember where a device was heard and count missed days ([#4660](https://github.com/MustardSeedNetworks/seed/issues/4660)) ([b9404af](https://github.com/MustardSeedNetworks/seed/commit/b9404afeb4e269830566e7babc76ad1385269cc6))
* **license:** warn before a license ends and explain an expired one ([#4603](https://github.com/MustardSeedNetworks/seed/issues/4603)) ([047dad3](https://github.com/MustardSeedNetworks/seed/commit/047dad3d2834c9a5322a63d668a6f6907fb86a5d))


### Bug Fixes

* **audit:** name the credentials that a change touches ([#4617](https://github.com/MustardSeedNetworks/seed/issues/4617)) ([0fec4a4](https://github.com/MustardSeedNetworks/seed/commit/0fec4a4840c5f8c0fde10c685c6498928f495419))
* **backup:** give a second file of the same second a name of its own ([#4658](https://github.com/MustardSeedNetworks/seed/issues/4658)) ([b8d2f3f](https://github.com/MustardSeedNetworks/seed/commit/b8d2f3f5d1bfc5213098ef7800cf78f8e16c67c7))
* **ci:** stop three test-setup faults that fail good runs ([#4651](https://github.com/MustardSeedNetworks/seed/issues/4651)) ([1ccd1e4](https://github.com/MustardSeedNetworks/seed/commit/1ccd1e4cb239199b856b8a77f94c23a2ca3cce68))
* **config:** start with a stored address that has no gateway ([#4645](https://github.com/MustardSeedNetworks/seed/issues/4645)) ([5263ee9](https://github.com/MustardSeedNetworks/seed/commit/5263ee9c7c495ba2996a8bb7a6bb6ddcd259202e))
* **database:** copy again when an older release ran after a failed upgrade ([#4607](https://github.com/MustardSeedNetworks/seed/issues/4607)) ([e1dfce7](https://github.com/MustardSeedNetworks/seed/commit/e1dfce7810ea820bae6529db97a75a5431a7443c))
* **database:** delete Bluetooth devices by scan days, not the calendar ([#4623](https://github.com/MustardSeedNetworks/seed/issues/4623)) ([1933ea5](https://github.com/MustardSeedNetworks/seed/commit/1933ea5be1aa1223f158b6839f386e0295740c86))
* **database:** keep when a device was heard, and its MAC address ([#4633](https://github.com/MustardSeedNetworks/seed/issues/4633)) ([a47a858](https://github.com/MustardSeedNetworks/seed/commit/a47a858f0ce1633609881ec419d16f23f12dbe34))
* **database:** refuse a database this version cannot use ([#4613](https://github.com/MustardSeedNetworks/seed/issues/4613)) ([291c685](https://github.com/MustardSeedNetworks/seed/commit/291c6852f2634a17f73606ebbd9e3e0b164cb059))
* **deviceconfig:** remove credentials from what a device says ([#4601](https://github.com/MustardSeedNetworks/seed/issues/4601)) ([dc070b0](https://github.com/MustardSeedNetworks/seed/commit/dc070b0fad4dcdcbbf13b44abf0e427df9bb242b))
* **dhcp:** read and renew the Windows lease through Windows itself ([#4647](https://github.com/MustardSeedNetworks/seed/issues/4647)) ([74b7664](https://github.com/MustardSeedNetworks/seed/commit/74b7664d0b717702cda7b7f1bca7ed4d744eb347))
* **discovery:** count a device as heard only when it answered ([#4655](https://github.com/MustardSeedNetworks/seed/issues/4655)) ([f7cdeb4](https://github.com/MustardSeedNetworks/seed/commit/f7cdeb401e837dc40895d90d3eafe620b9e011c2))
* **discovery:** give a scan the time its networks need ([#4671](https://github.com/MustardSeedNetworks/seed/issues/4671)) ([626c62a](https://github.com/MustardSeedNetworks/seed/commit/626c62a6fd346bcc679c898275e6ba611a021f7d))
* **discovery:** keep what a scan found when its time runs out ([#4667](https://github.com/MustardSeedNetworks/seed/issues/4667)) ([4052586](https://github.com/MustardSeedNetworks/seed/commit/405258695c7c2a35edb926afd869fbbabf828b88))
* **discovery:** show closed TCP ports as closed on Windows ([#4638](https://github.com/MustardSeedNetworks/seed/issues/4638)) ([55c1817](https://github.com/MustardSeedNetworks/seed/commit/55c18171b61936e0f98e9ae1ca3de4ec76970ba7))
* **discovery:** trace the real routers on Windows ([#4641](https://github.com/MustardSeedNetworks/seed/issues/4641)) ([541f4a8](https://github.com/MustardSeedNetworks/seed/commit/541f4a8e18ca4640eeab956508958c214cec6805))
* **gateway:** end a gateway test when Seed stops ([#4619](https://github.com/MustardSeedNetworks/seed/issues/4619)) ([6a5050b](https://github.com/MustardSeedNetworks/seed/commit/6a5050b1125523b53a0116c5a2606e0649a41ae3))
* **license:** say why licensing could not start ([#4609](https://github.com/MustardSeedNetworks/seed/issues/4609)) ([6ff3fc4](https://github.com/MustardSeedNetworks/seed/commit/6ff3fc4ce1d457d721d8949ac36dfd7d02e2874e))
* **network:** accept every adapter name Windows allows ([#4628](https://github.com/MustardSeedNetworks/seed/issues/4628)) ([6b684b9](https://github.com/MustardSeedNetworks/seed/commit/6b684b952c6d790839c44364942a5a9dcb029177))
* **network:** change Linux interfaces through their network manager ([#4665](https://github.com/MustardSeedNetworks/seed/issues/4665)) ([758f7a4](https://github.com/MustardSeedNetworks/seed/commit/758f7a49a3abce2782d55764d7925598ad881125))
* **network:** change only an approved interface that the request names ([#4653](https://github.com/MustardSeedNetworks/seed/issues/4653)) ([2c5e27d](https://github.com/MustardSeedNetworks/seed/commit/2c5e27d20502132f77e413c8ac0e4a6676345492))
* **network:** keep an interface approval with its Windows adapter ([#4630](https://github.com/MustardSeedNetworks/seed/issues/4630)) ([d863910](https://github.com/MustardSeedNetworks/seed/commit/d863910ee371606dd634c8fba851b7ee3847dcfb))
* **network:** put DHCP back as DHCP on macOS ([#4650](https://github.com/MustardSeedNetworks/seed/issues/4650)) ([ca3ab45](https://github.com/MustardSeedNetworks/seed/commit/ca3ab45fbcdbe4ed2380ba3f72c11e3f2ef18cfe))
* **network:** read the Windows network settings from Windows itself ([#4643](https://github.com/MustardSeedNetworks/seed/issues/4643)) ([37fc616](https://github.com/MustardSeedNetworks/seed/commit/37fc61684b3ff9b3521e79f88efcdf3c789f54e0))
* **network:** refuse a static address that another device has ([#4669](https://github.com/MustardSeedNetworks/seed/issues/4669)) ([23518d8](https://github.com/MustardSeedNetworks/seed/commit/23518d87584b77b55c87e81955f132fb599ff4af))
* **network:** show what an interface is really set to ([#4668](https://github.com/MustardSeedNetworks/seed/issues/4668)) ([c9459be](https://github.com/MustardSeedNetworks/seed/commit/c9459be7bbe7627409e3ddcf2c7dddc9207aebee))
* **reporting:** count the devices heard in the report's period ([#4635](https://github.com/MustardSeedNetworks/seed/issues/4635)) ([daf5cd7](https://github.com/MustardSeedNetworks/seed/commit/daf5cd7483bf6a306972a5419f357e21d3ca4bc2))
* **support:** say which code a support bundle could not read ([#4616](https://github.com/MustardSeedNetworks/seed/issues/4616)) ([ab71c11](https://github.com/MustardSeedNetworks/seed/commit/ab71c1152a9e72eaafcfdacbdb25ad61387939ae))
* **ui:** say how much space the database's log needs ([#4621](https://github.com/MustardSeedNetworks/seed/issues/4621)) ([d281862](https://github.com/MustardSeedNetworks/seed/commit/d2818621947a7909cc3363f3dc8f29d40edb2315))
* **update:** wait for a migration that gets on ([#4604](https://github.com/MustardSeedNetworks/seed/issues/4604)) ([ca0ff4b](https://github.com/MustardSeedNetworks/seed/commit/ca0ff4b4affe2be15d36677985159c8f47c54fb7))
* **vlan:** read an adapter's VLAN from Windows itself ([#4664](https://github.com/MustardSeedNetworks/seed/issues/4664)) ([7c6ef3e](https://github.com/MustardSeedNetworks/seed/commit/7c6ef3e19d8fb5425f5515f138c5fa1dbcb10c9b))


### Code Refactoring

* **database:** drop queries that only tests used ([#4631](https://github.com/MustardSeedNetworks/seed/issues/4631)) ([313de5f](https://github.com/MustardSeedNetworks/seed/commit/313de5fd4e57f0ffce99c4cd381926df4be1e0cc))
* **database:** name the client in reads and writes by ID ([#4626](https://github.com/MustardSeedNetworks/seed/issues/4626)) ([f92c532](https://github.com/MustardSeedNetworks/seed/commit/f92c5324bee7ca9f89c67e03833a5c34a3245dd5))
* **reporting:** delete the export and trends that nothing calls ([#4639](https://github.com/MustardSeedNetworks/seed/issues/4639)) ([91660dd](https://github.com/MustardSeedNetworks/seed/commit/91660ddc437dee1030e42c91234e77f793c4a872))


### Tests

* **ui:** use the shared test helpers ([#4605](https://github.com/MustardSeedNetworks/seed/issues/4605)) ([1b09fbe](https://github.com/MustardSeedNetworks/seed/commit/1b09fbef61e31195501001fe7af73ca60396e3d5))


### Continuous Integration

* move to .github 1.41.0 and split the Windows installer check ([#4673](https://github.com/MustardSeedNetworks/seed/issues/4673)) ([b56a035](https://github.com/MustardSeedNetworks/seed/commit/b56a035f7896478c7a89448ca77e081714262fdf))

## [0.308.0](https://github.com/MustardSeedNetworks/seed/compare/v0.307.0...v0.308.0) (2026-12-25)


### ⚠ BREAKING CHANGES

* **api:** GET /api/v1/reporting/logs, /logs/query, /logs/recent and /logs/stats need the admin role or an admin-scoped token.
* **update:** require the version in a rollback request, and never let one wait for a run ([#4569](https://github.com/MustardSeedNetworks/seed/issues/4569))
* **health:** the results of health checks no longer have serverVersion and responseTimeMs for HL7, serverAeTitle and echoTimeMs for DICOM, and codec and resolution for RTSP. PUT /api/v1/telemetry/probes/settings refuses a Modbus registerType other than holding, input, coil or discrete.

### Features

* **auth:** check the caller next to each change ([#4593](https://github.com/MustardSeedNetworks/seed/issues/4593)) ([ff3a042](https://github.com/MustardSeedNetworks/seed/commit/ff3a04261cb3c22e6d023aa23165a2aa6239a7aa))
* **license:** start the trial or enter a key in Settings ([#4545](https://github.com/MustardSeedNetworks/seed/issues/4545)) ([3e7c10f](https://github.com/MustardSeedNetworks/seed/commit/3e7c10f80a09918ce5c21e6bca164fc8dff819b0))


### Bug Fixes

* **alerts:** report webhook errors without the address ([#4551](https://github.com/MustardSeedNetworks/seed/issues/4551)) ([86674f5](https://github.com/MustardSeedNetworks/seed/commit/86674f531a53dd6a61f1ef0d40f081a292a6d102))
* **api:** keep the service log for administrators ([#4582](https://github.com/MustardSeedNetworks/seed/issues/4582)) ([da9c90e](https://github.com/MustardSeedNetworks/seed/commit/da9c90eb656ea0664761af1a1563fac4dd81faf3))
* **audit:** keep settings in the audit log by one rule ([#4571](https://github.com/MustardSeedNetworks/seed/issues/4571)) ([8e7d8ee](https://github.com/MustardSeedNetworks/seed/commit/8e7d8eea8f009763372194b4c5db4201553a1b59))
* **audit:** read the audit log after a restore ([#4597](https://github.com/MustardSeedNetworks/seed/issues/4597)) ([797e7cb](https://github.com/MustardSeedNetworks/seed/commit/797e7cbdc54cc9ddac5ce576e85b5957e6c89aa1))
* **auth:** change an account in one write, or not at all ([#4536](https://github.com/MustardSeedNetworks/seed/issues/4536)) ([eaa1718](https://github.com/MustardSeedNetworks/seed/commit/eaa171829acc046d0552d6ca92c72d9d6f7ef3ed))
* **auth:** check the session when an API token is stored ([#4557](https://github.com/MustardSeedNetworks/seed/issues/4557)) ([53414bf](https://github.com/MustardSeedNetworks/seed/commit/53414bf5b30932a9f9fef47084a3d4b38c1a2d77))
* **bluetooth:** restart a discovery that ends before the start reply ([#4555](https://github.com/MustardSeedNetworks/seed/issues/4555)) ([dc32f28](https://github.com/MustardSeedNetworks/seed/commit/dc32f28a000ccc4b028be5f116df78ec34ae536c))
* **credentials:** keep a saved credential with its client ([#4588](https://github.com/MustardSeedNetworks/seed/issues/4588)) ([f04b223](https://github.com/MustardSeedNetworks/seed/commit/f04b2234d16a6f090eab405179dc76b4ece45945))
* **database:** start with a write-ahead log of any size ([#4553](https://github.com/MustardSeedNetworks/seed/issues/4553)) ([047d8b5](https://github.com/MustardSeedNetworks/seed/commit/047d8b515e06000644fcccd5a48a32f092f792be))
* **discovery:** deliver a scan's phase events in order ([#4534](https://github.com/MustardSeedNetworks/seed/issues/4534)) ([c4f3421](https://github.com/MustardSeedNetworks/seed/commit/c4f3421528fc322c02c82681b05d1812af19deb6)), closes [#4527](https://github.com/MustardSeedNetworks/seed/issues/4527)
* **health:** drop result fields nothing fills and refuse unknown Modbus register types ([#4532](https://github.com/MustardSeedNetworks/seed/issues/4532)) ([956fd9b](https://github.com/MustardSeedNetworks/seed/commit/956fd9b1809144e242cce8940ae8a73ebf11a9f9))
* **hooks:** start each tool once per commit and push ([#4577](https://github.com/MustardSeedNetworks/seed/issues/4577)) ([1d0419d](https://github.com/MustardSeedNetworks/seed/commit/1d0419d4a153ba3f51b10b391ee645fa6f0b8b03))
* **license:** start a new install on its own edition, not on Pro's history ([#4548](https://github.com/MustardSeedNetworks/seed/issues/4548)) ([aaebd8f](https://github.com/MustardSeedNetworks/seed/commit/aaebd8f222b21afff0d95284269003a5ee7c594d))
* **macos:** put the launchd files in place whole ([#4540](https://github.com/MustardSeedNetworks/seed/issues/4540)) ([e8a6580](https://github.com/MustardSeedNetworks/seed/commit/e8a6580b11d3e14e290b167b387b1d0357ff889d))
* **outbound:** report request errors the same way everywhere ([#4568](https://github.com/MustardSeedNetworks/seed/issues/4568)) ([ef22e74](https://github.com/MustardSeedNetworks/seed/commit/ef22e74378c65d662f37c5c39835aa896d731ab0))
* **packaging:** refuse removal while an update is unfinished ([#4595](https://github.com/MustardSeedNetworks/seed/issues/4595)) ([21df69c](https://github.com/MustardSeedNetworks/seed/commit/21df69c73f9a2623f7e1542a85c2eb9b7e9a5809))
* **server:** close the database after the background components ([#4581](https://github.com/MustardSeedNetworks/seed/issues/4581)) ([64b353b](https://github.com/MustardSeedNetworks/seed/commit/64b353be58cdb63c7a85c8fdfa5c96de2614c300)), closes [#4580](https://github.com/MustardSeedNetworks/seed/issues/4580)
* **shutdown:** end a sweep and its lookups when Seed stops ([#4535](https://github.com/MustardSeedNetworks/seed/issues/4535)) ([cf520a3](https://github.com/MustardSeedNetworks/seed/commit/cf520a352d38f4e2e1fbc8b0af681e29aac106b1))
* **system:** name programs by their file name ([#4590](https://github.com/MustardSeedNetworks/seed/issues/4590)) ([34e6df7](https://github.com/MustardSeedNetworks/seed/commit/34e6df7cc17acdd8b9982be4c0252a595828e642))
* **ui:** put the card controls on the shared sizes ([#4543](https://github.com/MustardSeedNetworks/seed/issues/4543)) ([d125b22](https://github.com/MustardSeedNetworks/seed/commit/d125b22a603c6ecfec92bc4a0c946ebeff8f77a0))
* **ui:** put the last controls on the shared sizes and drop the accepted list ([#4547](https://github.com/MustardSeedNetworks/seed/issues/4547)) ([8665995](https://github.com/MustardSeedNetworks/seed/commit/866599503a167e3197c17b4a3a1858f5c30f37a9))
* **ui:** write four dates in the chosen language, and put Settings on the shared controls ([#4541](https://github.com/MustardSeedNetworks/seed/issues/4541)) ([e6ec24e](https://github.com/MustardSeedNetworks/seed/commit/e6ec24ec7cb5a3e133b5a15e068faf6a01198c95))
* **update:** require the version in a rollback request, and never let one wait for a run ([#4569](https://github.com/MustardSeedNetworks/seed/issues/4569)) ([efef3a7](https://github.com/MustardSeedNetworks/seed/commit/efef3a7ff35a425f13f756205fffb5bf5c766efe))
* **windows:** keep an archive in the service's folder the service's ([#4599](https://github.com/MustardSeedNetworks/seed/issues/4599)) ([9f9230a](https://github.com/MustardSeedNetworks/seed/commit/9f9230abeb9609dc59b1071b5e3f49be731ceb18))
* **windows:** keep the console's account out of the service's folders ([#4579](https://github.com/MustardSeedNetworks/seed/issues/4579)) ([c707b05](https://github.com/MustardSeedNetworks/seed/commit/c707b05a6b54b044d4cb9a1d7fdc850f74b03ee8))


### Tests

* **e2e:** wait for a press's answer before the page sweep goes on ([#4567](https://github.com/MustardSeedNetworks/seed/issues/4567)) ([8fa4054](https://github.com/MustardSeedNetworks/seed/commit/8fa405463ae471ae47869d96626fc469dffee978))
* **e2e:** wait for a press's answer before the settings sweep goes on ([#4539](https://github.com/MustardSeedNetworks/seed/issues/4539)) ([6b85228](https://github.com/MustardSeedNetworks/seed/commit/6b85228136a38b802d73487a21203356eab840ae))
* **ui:** give waits and tests time on a busy machine ([#4586](https://github.com/MustardSeedNetworks/seed/issues/4586)) ([75cd065](https://github.com/MustardSeedNetworks/seed/commit/75cd0657f8ebe4f64015b0c0e08f8bf0481388d1))
* **ui:** make every story show what it is called ([#4549](https://github.com/MustardSeedNetworks/seed/issues/4549)) ([96cdd64](https://github.com/MustardSeedNetworks/seed/commit/96cdd64957b7ca8b324e50152f7fb5533accc451))
* **ui:** stop unit tests timing out on a busy machine ([#4533](https://github.com/MustardSeedNetworks/seed/issues/4533)) ([23c08e5](https://github.com/MustardSeedNetworks/seed/commit/23c08e51354d91a6610f015ed73bca7b688354e4))


### Continuous Integration

* build SQLite's engine without race checking in the merge queue ([#4559](https://github.com/MustardSeedNetworks/seed/issues/4559)) ([659e699](https://github.com/MustardSeedNetworks/seed/commit/659e699d8b56e62eb485baf6ae9f5207cae544ef))
* **hooks:** make the pre-commit framework the only local hook system ([#4572](https://github.com/MustardSeedNetworks/seed/issues/4572)) ([63d0866](https://github.com/MustardSeedNetworks/seed/commit/63d086686a11ddba42d6b2f2e464dd3e1d7adde9))
* **release:** publish only what passed the acceptance run ([#4573](https://github.com/MustardSeedNetworks/seed/issues/4573)) ([8b9557c](https://github.com/MustardSeedNetworks/seed/commit/8b9557c5aacc1694b2b09c6d30a377f8c47f576b))


### Miscellaneous

* **ui:** take ui-shared 0.14.0 and keep design exceptions next to the code ([#4578](https://github.com/MustardSeedNetworks/seed/issues/4578)) ([0c726b6](https://github.com/MustardSeedNetworks/seed/commit/0c726b6842eb85d5ab3ad28b672f0ce281f87367))

## [0.307.0](https://github.com/MustardSeedNetworks/seed/compare/v0.306.0...v0.307.0) (2026-12-23)


### ⚠ BREAKING CHANGES

* **health:** PUT /api/v1/telemetry/probes/settings refuses the removed settings, the oauth2 authentication type and addresses with a user name in them, and check results no longer have the fields that were never filled. Upgrading clears the credentials FHIR checks already have, so they need to be entered again.
* **reports:** raw interface, IP SLA and link metrics recorded before this update (up to 7 days) are no longer shown; charts use the hourly rollups for that time, and the Free edition, which keeps none, starts empty. The old rows are purged within 7 days and their space is reused. To give it back to the disk at once, stop Seed and run `seed compact-database`.
* **database:** raw interface, IP SLA and link metrics recorded before this update (up to 7 days) are no longer shown. Charts use the hourly rollups for that time; the Free edition keeps none and starts empty. The old rows are purged over 7 days and their space is reused, so the database file keeps its size. To shrink it, stop Seed and run `seed compact-database`.

### Features

* **auth:** revoke API tokens with a password change, recovery or an administrator's reset ([#4521](https://github.com/MustardSeedNetworks/seed/issues/4521)) ([8b9e316](https://github.com/MustardSeedNetworks/seed/commit/8b9e31639c3661c0d5f8e1f5ef5746e583522361))
* **database:** store raw metrics in a tenth of the space ([#4484](https://github.com/MustardSeedNetworks/seed/issues/4484)) ([89b60e7](https://github.com/MustardSeedNetworks/seed/commit/89b60e79fd0cdbb73145b60ac52e34969e11da39))
* **health:** sign health checks in, and drop settings no check used ([#4505](https://github.com/MustardSeedNetworks/seed/issues/4505)) ([98c136e](https://github.com/MustardSeedNetworks/seed/commit/98c136e73aff7bdc6f2272220a4fe27ae23e1304))
* **settings:** audit log, API tokens from the command line, and run button layer ([#4462](https://github.com/MustardSeedNetworks/seed/issues/4462)) ([b2d1688](https://github.com/MustardSeedNetworks/seed/commit/b2d168836609b7931e0d9c2adad2b5a1f950fc7d))
* **ui:** read and push device configurations, and install software images ([#4399](https://github.com/MustardSeedNetworks/seed/issues/4399)) ([d49b62a](https://github.com/MustardSeedNetworks/seed/commit/d49b62a779a9bb3393f432b5ae8140bc9bf37961))
* **ui:** read Windows inventories, and connect Meraki and Palo Alto ([#4508](https://github.com/MustardSeedNetworks/seed/issues/4508)) ([24306d3](https://github.com/MustardSeedNetworks/seed/commit/24306d3db620a71b1e10b72682f36f5c12eb671f))
* **ui:** say when a copy fails, and keep read-only notes off section titles ([#4506](https://github.com/MustardSeedNetworks/seed/issues/4506)) ([dba2985](https://github.com/MustardSeedNetworks/seed/commit/dba29851d3a495235a1d484e45f786345c46f7bd))
* **ui:** sign in, recover and manage the account on the shared screens ([#4493](https://github.com/MustardSeedNetworks/seed/issues/4493)) ([27bc4ef](https://github.com/MustardSeedNetworks/seed/commit/27bc4efa6566bc14ddaff6857b3ab758d5bf0cd7))
* **ui:** take ui-shared 0.11.0, one Seed icon, dates in the chosen language and a smaller first load ([#4492](https://github.com/MustardSeedNetworks/seed/issues/4492)) ([f55d836](https://github.com/MustardSeedNetworks/seed/commit/f55d836784c18e61ae6181c8501663a4401b4a91))


### Bug Fixes

* **auth:** seal two-factor secrets, and let an administrator reset another user's sign-in factors ([#4511](https://github.com/MustardSeedNetworks/seed/issues/4511)) ([b99e669](https://github.com/MustardSeedNetworks/seed/commit/b99e669c545ad9fae9c4bc3274a3d6f3c632aab0))
* **cli:** carry the TLS certificate and key in a Windows backup ([#4464](https://github.com/MustardSeedNetworks/seed/issues/4464)) ([f0e548f](https://github.com/MustardSeedNetworks/seed/commit/f0e548f1e289947049bd0a137cda80b007e7296a))
* **database:** keep overwriting replaced values after the two-factor cleanup ([#4524](https://github.com/MustardSeedNetworks/seed/issues/4524)) ([da986f4](https://github.com/MustardSeedNetworks/seed/commit/da986f417c9fdd259e22f76aee37246b2bee2875))
* **install:** keep data on removal, uninstall on macOS, trust the service's own certificate ([#4490](https://github.com/MustardSeedNetworks/seed/issues/4490)) ([0de7a94](https://github.com/MustardSeedNetworks/seed/commit/0de7a949b4546a76227c33581953983a3508a0eb))
* **jobs:** keep a job's events in order on the stream ([#4526](https://github.com/MustardSeedNetworks/seed/issues/4526)) ([4e41183](https://github.com/MustardSeedNetworks/seed/commit/4e41183742121921785790c7ea97287eba1cf932)), closes [#4525](https://github.com/MustardSeedNetworks/seed/issues/4525)
* **license:** hold history when no edition is stored ([#4513](https://github.com/MustardSeedNetworks/seed/issues/4513)) ([e370c09](https://github.com/MustardSeedNetworks/seed/commit/e370c0978e4337cf763c5970473069ef690983c4))
* **reports:** generate one report at a time, with a time limit (D-SEED-211) ([#4496](https://github.com/MustardSeedNetworks/seed/issues/4496)) ([acd4bb9](https://github.com/MustardSeedNetworks/seed/commit/acd4bb9ce4519367314f60d9a9a7fe73346b556b))
* **retention:** keep history for 30 days after a license is lost (D-SEED-234) ([#4499](https://github.com/MustardSeedNetworks/seed/issues/4499)) ([3d5519b](https://github.com/MustardSeedNetworks/seed/commit/3d5519b0413675f30df770185225a6b6c4dd233a))
* **settings:** remove the link speed setting, which nothing applied ([#4476](https://github.com/MustardSeedNetworks/seed/issues/4476)) ([3f24558](https://github.com/MustardSeedNetworks/seed/commit/3f24558938f2bab7b27805ea669e32b4ab1b66ca))
* **test:** end a stalled Storybook run and name the file it is stuck on ([#4494](https://github.com/MustardSeedNetworks/seed/issues/4494)) ([5dcb4ef](https://github.com/MustardSeedNetworks/seed/commit/5dcb4ef8074f1f7554a30afe810958d2cdc9bbc3))
* **tls:** make the certificate firefox accepts, and finish cut-off updates ([#4507](https://github.com/MustardSeedNetworks/seed/issues/4507)) ([cd5f231](https://github.com/MustardSeedNetworks/seed/commit/cd5f23196dad0b51c39f124d0579d59069845d55))
* **ui:** make every Settings action and the speed test answer the user ([#4500](https://github.com/MustardSeedNetworks/seed/issues/4500)) ([01da80a](https://github.com/MustardSeedNetworks/seed/commit/01da80ac643ded5d2fa03cc57d560cca78dbd756))
* **ui:** make the topology map readable on phones and tidy labels, search boxes, fonts and touch sizes ([#4504](https://github.com/MustardSeedNetworks/seed/issues/4504)) ([75f6a86](https://github.com/MustardSeedNetworks/seed/commit/75f6a86954ca2dfb18a57d124986f8abe8bde077))
* **update:** keep the current access settings and the audit log when an older state is put back ([#4488](https://github.com/MustardSeedNetworks/seed/issues/4488)) ([025591c](https://github.com/MustardSeedNetworks/seed/commit/025591ce004f805681cb0a593eadc7330018b6b9))


### Code Refactoring

* **support:** redact the support bundle config with the shared redactor (F-54) ([#4483](https://github.com/MustardSeedNetworks/seed/issues/4483)) ([9711da7](https://github.com/MustardSeedNetworks/seed/commit/9711da77c7805235a4a779936efaea885b2f3f54))
* **update:** use the shared update command and browser launcher (F-42, F-85) ([#4485](https://github.com/MustardSeedNetworks/seed/issues/4485)) ([1644de8](https://github.com/MustardSeedNetworks/seed/commit/1644de8599a8f32b33f1280eaa2c57bdfc2e4462))


### Tests

* **e2e:** close the sessions that slow the WebKit settings tests ([#4518](https://github.com/MustardSeedNetworks/seed/issues/4518)) ([d2e5458](https://github.com/MustardSeedNetworks/seed/commit/d2e5458028e1fcb7365adfd534acfa3327b618c1))
* **ui:** move render, layout and stubbed-page checks out of the browser suite ([#4383](https://github.com/MustardSeedNetworks/seed/issues/4383)) ([3378f3a](https://github.com/MustardSeedNetworks/seed/commit/3378f3aa9b746bcb0336aa1b90a0031f12b68377))
* **ui:** press every action on every Pro page, and fix what it found ([#4440](https://github.com/MustardSeedNetworks/seed/issues/4440)) ([b329a1e](https://github.com/MustardSeedNetworks/seed/commit/b329a1ed3e67707ca85b7d9fe84a56b1b5a3f631))


### Continuous Integration

* call the shared workflows and test the Windows upgrade ([#4491](https://github.com/MustardSeedNetworks/seed/issues/4491)) ([b8d8f4b](https://github.com/MustardSeedNetworks/seed/commit/b8d8f4b3fb3e6bc8de96314c493eb8fa9c332995))
* check breaking changes on the release PR ([#4503](https://github.com/MustardSeedNetworks/seed/issues/4503)) ([7291a0a](https://github.com/MustardSeedNetworks/seed/commit/7291a0af21d7a00dcba1e001f8980456d4a84a04))
* restore a Go build cache and leave the full suite to the queue ([#4510](https://github.com/MustardSeedNetworks/seed/issues/4510)) ([0c671f5](https://github.com/MustardSeedNetworks/seed/commit/0c671f5a5c1bc85e4da884dd416890906d933b32))
* run the full suite nightly and release only from a passing commit ([#4516](https://github.com/MustardSeedNetworks/seed/issues/4516)) ([edce27a](https://github.com/MustardSeedNetworks/seed/commit/edce27ab7bf9a6e5f79204ab218f76b2c65cad9b))
* **ui:** gate Seed's screens on the shared sizes and screenshots ([#4522](https://github.com/MustardSeedNetworks/seed/issues/4522)) ([9584c3a](https://github.com/MustardSeedNetworks/seed/commit/9584c3aaa392cd7f0ac77c6aeb8a7b80ca2c5e75))

## [0.306.0](https://github.com/MustardSeedNetworks/seed/compare/v0.305.0...v0.306.0) (2026-12-22)


### ⚠ BREAKING CHANGES

* **settings:** tie stored secrets to the destination they were entered for ([#4482](https://github.com/MustardSeedNetworks/seed/issues/4482)): changing only an alert or integration destination answers 400 until the secret is sent too. Profile answers and exports carry no alert secrets.
* **restore:** seed restore asks before it replaces a database, so scripts need --yes, and it no longer restores API tokens.
* **profiles:** profile answers and exports carry no check or SNMP credentials, and a viewer gets the webhook's scheme and host only.
* **snmp:** raise interface down on the anomaly engine for ports seen up or labelled (D-SEED-171) ([#4355](https://github.com/MustardSeedNetworks/seed/issues/4355))

### Features

* **ui:** notice, setup step and help controls use the shared Button (UI-C-SEED-2) ([#4419](https://github.com/MustardSeedNetworks/seed/issues/4419)) ([413992e](https://github.com/MustardSeedNetworks/seed/commit/413992e1623eccc306f51acba35b8480cbc3eadd))
* **ui:** page controls, headings and alert details share one scale and font (UI-C-SEED-2) ([#4430](https://github.com/MustardSeedNetworks/seed/issues/4430)) ([6e23b2a](https://github.com/MustardSeedNetworks/seed/commit/6e23b2a3738ed203cadf140b1a0de099ba79b7e1))
* **ui:** profile controls use the shared Button (UI-C-SEED-2) ([#4416](https://github.com/MustardSeedNetworks/seed/issues/4416)) ([b0e1bf4](https://github.com/MustardSeedNetworks/seed/commit/b0e1bf43cfef652e35ecd6102dcffa4384c9d6db))
* **ui:** use one Seed mark and one button size in Network Discovery (UI-C-SEED-2) ([#4438](https://github.com/MustardSeedNetworks/seed/issues/4438)) ([501cfc0](https://github.com/MustardSeedNetworks/seed/commit/501cfc03beffdee4e31f59e594e6aca517942d7c))


### Bug Fixes

* **install:** print the setup link on a new Mac ([#4451](https://github.com/MustardSeedNetworks/seed/issues/4451)) ([9819e9b](https://github.com/MustardSeedNetworks/seed/commit/9819e9bc0154755207f3051e5861fd7d04c6df21))
* **profiles:** leave check credentials out of profiles and exports ([#4471](https://github.com/MustardSeedNetworks/seed/issues/4471)) ([adaf7ac](https://github.com/MustardSeedNetworks/seed/commit/adaf7aca2a1338a3fc72ddf69c4c31f02ee49f84))
* **restore:** keep the current access settings and use the backup's file locations ([#4481](https://github.com/MustardSeedNetworks/seed/issues/4481)) ([11a8b59](https://github.com/MustardSeedNetworks/seed/commit/11a8b596c8352e3cb805bad386f422a89b2b295e))
* **service:** start after an administrator's commands in any shell ([#4437](https://github.com/MustardSeedNetworks/seed/issues/4437)) ([075abb3](https://github.com/MustardSeedNetworks/seed/commit/075abb3293bdf000c281b66ca45df263fba5c5f0))
* **settings:** tie stored secrets to the destination they were entered for ([#4482](https://github.com/MustardSeedNetworks/seed/issues/4482)) ([f852a07](https://github.com/MustardSeedNetworks/seed/commit/f852a073301d6b843e591b85e823933049a5e163))
* **snmp:** raise interface down on the anomaly engine for ports seen up or labelled (D-SEED-171) ([#4355](https://github.com/MustardSeedNetworks/seed/issues/4355)) ([03ce66e](https://github.com/MustardSeedNetworks/seed/commit/03ce66ec57067a32f9ab5489b0d7ab48d360a31c))
* **ui:** reopen a live event stream the server refused once ([#4465](https://github.com/MustardSeedNetworks/seed/issues/4465)) ([aa9bdb4](https://github.com/MustardSeedNetworks/seed/commit/aa9bdb47c613731d44100f3e45f7a9072161435c))
* **ui:** stack the phone page header and even out the rail icons (ui-shared 0.10.0) ([#4459](https://github.com/MustardSeedNetworks/seed/issues/4459)) ([c19ec02](https://github.com/MustardSeedNetworks/seed/commit/c19ec020279300933d614fb7c34c0417eabe6e65))
* **update:** install the release's MSI on Windows and start it at once (D-SEED-186) ([#4435](https://github.com/MustardSeedNetworks/seed/issues/4435)) ([fc8a884](https://github.com/MustardSeedNetworks/seed/commit/fc8a88448803455ba6630583e38463a865ccc469))


### Continuous Integration

* lint the darwin and Windows trees in ci-backend and gate stale release PRs ([#4311](https://github.com/MustardSeedNetworks/seed/issues/4311)) ([42f7259](https://github.com/MustardSeedNetworks/seed/commit/42f72596ca3ee3cb835eba4041ab58e2c8c6137e))


### Miscellaneous

* **deps:** write archives with the shared private-file call ([#4428](https://github.com/MustardSeedNetworks/seed/issues/4428)) ([bec0e79](https://github.com/MustardSeedNetworks/seed/commit/bec0e796329b2044773b64338c07c0d42d4fae4d)), closes [#4425](https://github.com/MustardSeedNetworks/seed/issues/4425)
* test against NIAC v0.159.0, made-up network names, and the macOS license note ([#4486](https://github.com/MustardSeedNetworks/seed/issues/4486)) ([d96a728](https://github.com/MustardSeedNetworks/seed/commit/d96a7286c98ded6f28f5abd232ee7c3a7b942e16))

## [0.305.0](https://github.com/MustardSeedNetworks/seed/compare/v0.304.0...v0.305.0) (2026-12-22)


### ⚠ BREAKING CHANGES

* **settings:** Windows installs must enter their stored secrets again, once: SNMP communities and passwords, device passwords, API keys and tokens. The Windows service never saved the key that seals them, so the stored copies cannot be read. On every platform Seed now refuses to start when credential.key cannot be used, and names the file and the fix.
* **alerts:** make the built-in listener rules rows and let PUT replace the set (D-SEED-172) ([#4335](https://github.com/MustardSeedNetworks/seed/issues/4335))

### Features

* **auth:** account screen backend, with TOTP enrolment that can no longer switch TOTP off (UI-AUTH-SEED part 2) ([#4361](https://github.com/MustardSeedNetworks/seed/issues/4361)) ([7877a9f](https://github.com/MustardSeedNetworks/seed/commit/7877a9f9bb4cc54215290c404496bfcb69f9575d))
* **autotest:** grade the Wi-Fi link of a wireless interface (D-SEED-174) ([#4321](https://github.com/MustardSeedNetworks/seed/issues/4321)) ([f56c5fc](https://github.com/MustardSeedNetworks/seed/commit/f56c5fc81431bc848f0bdcedd7078eabdd72735a))
* **database:** copy the database before an update changes it ([#4423](https://github.com/MustardSeedNetworks/seed/issues/4423)) ([8f07913](https://github.com/MustardSeedNetworks/seed/commit/8f07913ac36c2492fcf5da10c97027ddbc955c85))
* **discovery:** let operators class wired devices and raise the unauthorized ones (S6-3d) ([#4370](https://github.com/MustardSeedNetworks/seed/issues/4370)) ([7fb73ab](https://github.com/MustardSeedNetworks/seed/commit/7fb73ab35bd950cdc659b1254e25331d7deec92e))
* **install:** open Seed from the Windows Start Menu (LS-SEED) ([#4433](https://github.com/MustardSeedNetworks/seed/issues/4433)) ([6c0eecb](https://github.com/MustardSeedNetworks/seed/commit/6c0eecb93b48d3e94fb13ccb58d2aff583ef5ceb))
* **setup:** recover the setup code without a restart (FR-F6) ([#4378](https://github.com/MustardSeedNetworks/seed/issues/4378)) ([3b622b0](https://github.com/MustardSeedNetworks/seed/commit/3b622b0c2b206a2d548bfc0c363bc9a5a38b7873))
* **ui:** card controls use the shared Button (UI-C-SEED-2) ([#4360](https://github.com/MustardSeedNetworks/seed/issues/4360)) ([cfca2df](https://github.com/MustardSeedNetworks/seed/commit/cfca2df8abefe3185b4f9d55dbb574a762877b0e))
* **ui:** settings controls use the shared Button (UI-C-SEED-2) ([#4357](https://github.com/MustardSeedNetworks/seed/issues/4357)) ([4f05e6b](https://github.com/MustardSeedNetworks/seed/commit/4f05e6bc71e7f60d5a469d4dd525057a670b550f))
* **ui:** shared components use the shared Button and one monospace font (UI-C-SEED-2) ([#4413](https://github.com/MustardSeedNetworks/seed/issues/4413)) ([a287221](https://github.com/MustardSeedNetworks/seed/commit/a2872216bf9ee410ccbb1170715ea2c6d12823bb))
* **ui:** show the checks that did not run and why an alert happened ([#4390](https://github.com/MustardSeedNetworks/seed/issues/4390)) ([1384af3](https://github.com/MustardSeedNetworks/seed/commit/1384af3f51e1692242c828f2b05bdc9780fb477a)), closes [#3389](https://github.com/MustardSeedNetworks/seed/issues/3389) [#3064](https://github.com/MustardSeedNetworks/seed/issues/3064) [#3026](https://github.com/MustardSeedNetworks/seed/issues/3026)


### Bug Fixes

* **alerts:** advance the high-water mark after an empty scan ([#4391](https://github.com/MustardSeedNetworks/seed/issues/4391)) ([a820456](https://github.com/MustardSeedNetworks/seed/commit/a82045672b9ba8eefdd2e8d6a93303dc82459e28)), closes [#4371](https://github.com/MustardSeedNetworks/seed/issues/4371)
* **alerts:** make the built-in listener rules rows and let PUT replace the set (D-SEED-172) ([#4335](https://github.com/MustardSeedNetworks/seed/issues/4335)) ([a21479f](https://github.com/MustardSeedNetworks/seed/commit/a21479f1189991f51d0d2c4adf2a82125bdce79d))
* **alerts:** raise alerts missed by a failed insert or a restart ([#4374](https://github.com/MustardSeedNetworks/seed/issues/4374)) ([6e4809a](https://github.com/MustardSeedNetworks/seed/commit/6e4809af01ca38ee7fd12019a90aa824ef01b6d7))
* **anomaly:** close anomalies that ended while Seed was stopped ([#4417](https://github.com/MustardSeedNetworks/seed/issues/4417)) ([54eb8b9](https://github.com/MustardSeedNetworks/seed/commit/54eb8b9e6e9a4ac3fa599cebbdd7657bdf644416))
* **auth:** count failed sign-ins the database could not save ([#4400](https://github.com/MustardSeedNetworks/seed/issues/4400)) ([375652c](https://github.com/MustardSeedNetworks/seed/commit/375652c29da232d07c8c39e502a2d48ca18960d6))
* **auth:** require a step-up for every user, role and API-token change ([#4358](https://github.com/MustardSeedNetworks/seed/issues/4358)) ([cca214d](https://github.com/MustardSeedNetworks/seed/commit/cca214d8e95178a7610f8e58bef5bc2a5e1e62da))
* **cli:** use the installed macOS layout and let Windows back up ([#4375](https://github.com/MustardSeedNetworks/seed/issues/4375)) ([2bdd369](https://github.com/MustardSeedNetworks/seed/commit/2bdd369bb545dfed5dd1a32ded81c46cb1ea0cf1))
* **config:** ask an administrator to confirm a configuration restore ([#4414](https://github.com/MustardSeedNetworks/seed/issues/4414)) ([c08d484](https://github.com/MustardSeedNetworks/seed/commit/c08d484cc6a8d986b268cd6263fa3de1fdf47c5d)), closes [#4412](https://github.com/MustardSeedNetworks/seed/issues/4412)
* **database:** commit every migration together with its version ([#4388](https://github.com/MustardSeedNetworks/seed/issues/4388)) ([122b61c](https://github.com/MustardSeedNetworks/seed/commit/122b61cb99bce276fd1bd14dbecdc7fee9f4903c)), closes [#4385](https://github.com/MustardSeedNetworks/seed/issues/4385)
* **database:** keep retention purges working on a full disk ([#4368](https://github.com/MustardSeedNetworks/seed/issues/4368)) ([582a50c](https://github.com/MustardSeedNetworks/seed/commit/582a50c902753aa3503d86ed44412139e5b5d58d))
* **discovery:** show how much of each subnet a sweep covered ([#4422](https://github.com/MustardSeedNetworks/seed/issues/4422)) ([96cb922](https://github.com/MustardSeedNetworks/seed/commit/96cb92217b9abfc2c04bdee64ffa3fb24921bb77))
* **export:** include health checks, devices and the public address ([#4402](https://github.com/MustardSeedNetworks/seed/issues/4402)) ([650739a](https://github.com/MustardSeedNetworks/seed/commit/650739a4cc6f4186f9868510352aa0b2b871b68e))
* **health:** keep check results and credentials when settings are saved ([#4461](https://github.com/MustardSeedNetworks/seed/issues/4461)) ([554b7b8](https://github.com/MustardSeedNetworks/seed/commit/554b7b8467d1964ac44d6193f1d832952210cf4f))
* **install:** keep the service's settings on a Windows upgrade and retry release signing ([#4434](https://github.com/MustardSeedNetworks/seed/issues/4434)) ([3084686](https://github.com/MustardSeedNetworks/seed/commit/3084686e0f2cef0e8ff12ffef17f31378723facb))
* **install:** put the seed command on the PATH on macOS ([#4448](https://github.com/MustardSeedNetworks/seed/issues/4448)) ([9111489](https://github.com/MustardSeedNetworks/seed/commit/9111489f057f1f9e27141fcb10e7dfae93fd16c4))
* **install:** stop the Windows installer restarting the machine, and show upgrade notes on releases ([#4415](https://github.com/MustardSeedNetworks/seed/issues/4415)) ([cbd6777](https://github.com/MustardSeedNetworks/seed/commit/cbd6777225e7c105e1e20c73f134489db9b84699))
* **license:** let the banner's command run while Seed runs ([#4444](https://github.com/MustardSeedNetworks/seed/issues/4444)) ([e489ba5](https://github.com/MustardSeedNetworks/seed/commit/e489ba537a83fc22fd6ffcd46a5b51eb3c6b7b13))
* **license:** never drop to a lower edition without saying so ([#4409](https://github.com/MustardSeedNetworks/seed/issues/4409)) ([effe1b8](https://github.com/MustardSeedNetworks/seed/commit/effe1b81f9262fe2a163018c46fb76be2ae43353))
* **profiles:** keep what a save does not send ([#4445](https://github.com/MustardSeedNetworks/seed/issues/4445)) ([e152a07](https://github.com/MustardSeedNetworks/seed/commit/e152a0737b2a9c35f9043e270ae431e2baaf776e))
* **server:** wait for the maintenance loop before closing the database ([#4432](https://github.com/MustardSeedNetworks/seed/issues/4432)) ([2cf5495](https://github.com/MustardSeedNetworks/seed/commit/2cf54950a6d0b2c719d4fd94876ce528f40022d5))
* **settings:** show a stored secret that must be entered again ([#4404](https://github.com/MustardSeedNetworks/seed/issues/4404)) ([2b4ca57](https://github.com/MustardSeedNetworks/seed/commit/2b4ca5766ba39cf60c533ab79ecf55acecb74fec))
* **setup:** create the data directory and leave files to the service account ([#4395](https://github.com/MustardSeedNetworks/seed/issues/4395)) ([dcdd689](https://github.com/MustardSeedNetworks/seed/commit/dcdd689b3b5ea57a8c50fcd8eac8502d74a54d92)), closes [#4389](https://github.com/MustardSeedNetworks/seed/issues/4389)


### Tests

* cover a TFTP request flood, the http redirect and unsupported reports ([#4418](https://github.com/MustardSeedNetworks/seed/issues/4418)) ([3464e64](https://github.com/MustardSeedNetworks/seed/commit/3464e64ef0eb03215d92a7cc278ca09426b3c506)), closes [#3436](https://github.com/MustardSeedNetworks/seed/issues/3436) [#3450](https://github.com/MustardSeedNetworks/seed/issues/3450) [#2685](https://github.com/MustardSeedNetworks/seed/issues/2685)
* **e2e:** drive lockout and session expiry on a real daemon ([#4442](https://github.com/MustardSeedNetworks/seed/issues/4442)) ([a23dbe7](https://github.com/MustardSeedNetworks/seed/commit/a23dbe7b6d8e97aec4952cb914132e0728b24c75))
* **e2e:** drive polling, alerts, reports, licensing, roles and tokens on a licensed daemon ([#4369](https://github.com/MustardSeedNetworks/seed/issues/4369)) ([20da017](https://github.com/MustardSeedNetworks/seed/commit/20da0176570b0d73e85e7e0c8f06de1b5250ebef))
* **sso:** cover admin mapping and sign-in with the provider down ([#4367](https://github.com/MustardSeedNetworks/seed/issues/4367)) ([88f2a92](https://github.com/MustardSeedNetworks/seed/commit/88f2a92bc32eebe34adff2f3a3087701f563598c))
* **ui:** check contrast, 200% zoom and keyboard use on every page ([#4424](https://github.com/MustardSeedNetworks/seed/issues/4424)) ([2dc38e0](https://github.com/MustardSeedNetworks/seed/commit/2dc38e04b6d31e162240b7d807e713e84ea6988b))


### Miscellaneous

* **ui:** adopt auth-ui 0.18.1 (UI-AUTH-SEED part 1) ([#4334](https://github.com/MustardSeedNetworks/seed/issues/4334)) ([5502871](https://github.com/MustardSeedNetworks/seed/commit/550287118d9a509cc59400f26a57d579acc2db58))

## [0.304.0](https://github.com/MustardSeedNetworks/seed/compare/v0.303.0...v0.304.0) (2026-12-22)


### ⚠ BREAKING CHANGES

* **config:** Windows installs must enter their stored secrets again, once: SNMP communities and passwords, device passwords, API keys and tokens. The Windows service never saved the key that seals them, so the stored copies cannot be read. On every platform Seed now refuses to start when credential.key cannot be used, and names the file and the fix.
* **tls:** license state in a group- or world-writable directory, or one owned by an untrusted account, now loads as unreadable (Free).
* **license:** a pre-alpha service install keeps its license in /etc/seed now, not in the service account's home. Re-enter the key once with `sudo -u seed seed license activate -k <KEY>`.

### Features

* **auth:** reset a forgotten password with a passkey ([#4284](https://github.com/MustardSeedNetworks/seed/issues/4284)) ([48dfae5](https://github.com/MustardSeedNetworks/seed/commit/48dfae5f2036ba9f35d577c5e113d269e66456e2))
* **tls:** serve a renewed certificate without a restart (roots v0.67.0) ([#4333](https://github.com/MustardSeedNetworks/seed/issues/4333)) ([d587523](https://github.com/MustardSeedNetworks/seed/commit/d587523b27871a8f3ae3632b02eb5cc29815d813))
* **ui:** adopt the shared type and spacing scale (UI-C-SEED-1) ([#4343](https://github.com/MustardSeedNetworks/seed/issues/4343)) ([2fcba50](https://github.com/MustardSeedNetworks/seed/commit/2fcba50a5026d98dbbcce6e27f5c1c56967f7fac))
* **ui:** manage SNMP credentials from the devices page ([#4320](https://github.com/MustardSeedNetworks/seed/issues/4320)) ([64d86bd](https://github.com/MustardSeedNetworks/seed/commit/64d86bdffb6a3f30bbc9f781172f4111f8374920))


### Bug Fixes

* **alerts:** bind HTTPS before the alert replay and prime every target ([#4319](https://github.com/MustardSeedNetworks/seed/issues/4319)) ([cd9b4f8](https://github.com/MustardSeedNetworks/seed/commit/cd9b4f8a50e27071f96a9aade6051e4288e1392b))
* **audit:** record who changed each setting, with before and after (D-SEED-153) ([#4340](https://github.com/MustardSeedNetworks/seed/issues/4340)) ([66bb2ae](https://github.com/MustardSeedNetworks/seed/commit/66bb2aeaa1519bb6210738875000f88ad334a5ae))
* **auth:** refuse a sign-in when account state cannot be read ([#4381](https://github.com/MustardSeedNetworks/seed/issues/4381)) ([c851ea5](https://github.com/MustardSeedNetworks/seed/commit/c851ea53344efbb637dd35b51ab7eac1f03d40dd)), closes [#4379](https://github.com/MustardSeedNetworks/seed/issues/4379)
* **auth:** require the current password to change your own password ([#4306](https://github.com/MustardSeedNetworks/seed/issues/4306)) ([31da646](https://github.com/MustardSeedNetworks/seed/commit/31da646951d98618777cc72eb732adb44a884867))
* **config:** refuse to start on an unusable credential key ([#4387](https://github.com/MustardSeedNetworks/seed/issues/4387)) ([11542ed](https://github.com/MustardSeedNetworks/seed/commit/11542eda47d880d0b2e7827a13d202349c380548))
* **database:** refuse to start on a database that will not open ([#4354](https://github.com/MustardSeedNetworks/seed/issues/4354)) ([e5dccef](https://github.com/MustardSeedNetworks/seed/commit/e5dccefc04a8d5bba6ccff1f3adfcad8d65d58be))
* **dhcp:** write the lease probe's files where a confined dhclient may ([#4325](https://github.com/MustardSeedNetworks/seed/issues/4325)) ([9183f98](https://github.com/MustardSeedNetworks/seed/commit/9183f981c485a4622d9f47956e0a8c22a6be1d73))
* **discovery:** judge hosts by the majority and refresh IP-MIB each sweep ([#4304](https://github.com/MustardSeedNetworks/seed/issues/4304)) ([9e1c067](https://github.com/MustardSeedNetworks/seed/commit/9e1c067dbeb04389ad024fd621150f51e7d5ddf6))
* **e2e:** give the root-run seed a root-owned HOME in the NIAC E2E harnesses ([#4347](https://github.com/MustardSeedNetworks/seed/issues/4347)) ([6ad4a5b](https://github.com/MustardSeedNetworks/seed/commit/6ad4a5b2a7babfafb8ce643dc89968cb2c2f68db))
* **ifrate:** rate loopback, virtual and tunnel interfaces without a line rate ([#4308](https://github.com/MustardSeedNetworks/seed/issues/4308)) ([837fcbf](https://github.com/MustardSeedNetworks/seed/commit/837fcbfb5f23b9a16cf0431a381d8afa7d6e8b6d))
* **license:** keep a service install's license in the service's directory ([#4314](https://github.com/MustardSeedNetworks/seed/issues/4314)) ([8307474](https://github.com/MustardSeedNetworks/seed/commit/830747457beb2b27a0bb142ba125013040fb4a81))
* **license:** keep root's license in the system config directory, never under the caller's HOME ([#4351](https://github.com/MustardSeedNetworks/seed/issues/4351)) ([de826e3](https://github.com/MustardSeedNetworks/seed/commit/de826e308ca1b7fa348de36af2ebf996b0db24b3)), closes [#4350](https://github.com/MustardSeedNetworks/seed/issues/4350)
* **listener:** parse syslog headers past the timestamp and retry SNMP by default ([#4303](https://github.com/MustardSeedNetworks/seed/issues/4303)) ([ef38867](https://github.com/MustardSeedNetworks/seed/commit/ef38867478ca267befa8d4f921fe5a5db8d4e3d8))
* **multicast:** report when a listen has joined its group ([#4353](https://github.com/MustardSeedNetworks/seed/issues/4353)) ([03df2df](https://github.com/MustardSeedNetworks/seed/commit/03df2dff8e6acd69fb98b85ef0352f7a55736c2f))
* **polling:** record a partial poll as partial and show it as a warning ([#4312](https://github.com/MustardSeedNetworks/seed/issues/4312)) ([e92a501](https://github.com/MustardSeedNetworks/seed/commit/e92a501568dc6b3733dc77fec44e3b938c8250cd))
* **retention:** keep SNMP observations two days and warn on a low data disk ([#4301](https://github.com/MustardSeedNetworks/seed/issues/4301)) ([c59bce8](https://github.com/MustardSeedNetworks/seed/commit/c59bce89920f5125e77bef18da18e06ae31a456f)), closes [#4300](https://github.com/MustardSeedNetworks/seed/issues/4300)
* **snmp:** poll with the install's snmp settings and a GETBULK of 10 ([#4309](https://github.com/MustardSeedNetworks/seed/issues/4309)) ([9dca2fd](https://github.com/MustardSeedNetworks/seed/commit/9dca2fdd82e0767c6a4c0d63feb50cf20c5c9216))
* **snmp:** read ifInErrors and FCS errors in one request, and run the packs on SNMP changes ([#4330](https://github.com/MustardSeedNetworks/seed/issues/4330)) ([81b6ce7](https://github.com/MustardSeedNetworks/seed/commit/81b6ce7ec545f5ae69cf561dbc6ee13e5b9a2fac))
* **snmp:** treat a falling error or discard counter as a reset, not a wrap ([#4341](https://github.com/MustardSeedNetworks/seed/issues/4341)) ([e1fa97a](https://github.com/MustardSeedNetworks/seed/commit/e1fa97a44569cc51f3df13dc7c834c1c4420e206))
* **support:** redact the alert webhook address in the support bundle ([#4364](https://github.com/MustardSeedNetworks/seed/issues/4364)) ([09965ef](https://github.com/MustardSeedNetworks/seed/commit/09965ef0bcc3fa0a313f4d369bc7fe19ac4d0f20))
* **topology:** name more vendors and address a polled node at its target ([#4310](https://github.com/MustardSeedNetworks/seed/issues/4310)) ([76a6896](https://github.com/MustardSeedNetworks/seed/commit/76a68966273f44c30354a8642cdf85652d586b23))


### Performance Improvements

* **database:** drop the three metrics indexes no query needs (D-SEED-165) ([#4323](https://github.com/MustardSeedNetworks/seed/issues/4323)) ([06a9226](https://github.com/MustardSeedNetworks/seed/commit/06a922689a640ae4c0e49673b911eb5ea32c183d))
* **observations:** give every observation list a lower time bound ([#4339](https://github.com/MustardSeedNetworks/seed/issues/4339)) ([5241d07](https://github.com/MustardSeedNetworks/seed/commit/5241d07d41dfb92d279f824ca834b7dfda7538fa)), closes [#4336](https://github.com/MustardSeedNetworks/seed/issues/4336)


### Documentation

* name the Windows MSI in the artifact list, the install guide and seed help install ([#4316](https://github.com/MustardSeedNetworks/seed/issues/4316)) ([8d40a4d](https://github.com/MustardSeedNetworks/seed/commit/8d40a4d345a75e6f6f5dcce00e2c0bdd083a6103))


### Tests

* **dns:** make the lookup tests hermetic ([#4297](https://github.com/MustardSeedNetworks/seed/issues/4297)) ([e62514c](https://github.com/MustardSeedNetworks/seed/commit/e62514cc370fbe90ac593d9eabe1b3f0eab520fb)), closes [#4296](https://github.com/MustardSeedNetworks/seed/issues/4296)
* **storybook:** fail a run that stalls after its last story file (D-SEED-156) ([#4331](https://github.com/MustardSeedNetworks/seed/issues/4331)) ([8e07777](https://github.com/MustardSeedNetworks/seed/commit/8e07777d37ab88ba64e58b25bf2fb6edd65ca7f4))


### Continuous Integration

* add NIAC Packs Gate, a check that reports on every PR and queue entry ([#4299](https://github.com/MustardSeedNetworks/seed/issues/4299)) ([eef676d](https://github.com/MustardSeedNetworks/seed/commit/eef676d6928b6adc742f0554e3a55eb2204de780))
* bound and split the Windows Service checks so a hang fails fast and names itself (G-72) ([#4328](https://github.com/MustardSeedNetworks/seed/issues/4328)) ([21d79a9](https://github.com/MustardSeedNetworks/seed/commit/21d79a9a5e61f75dbeda4c02ca6093ec0679ae39))
* install the pinned clang-format from PyPI for the bridge-format job (G-64) ([#4271](https://github.com/MustardSeedNetworks/seed/issues/4271)) ([fb2adb8](https://github.com/MustardSeedNetworks/seed/commit/fb2adb89f93afc495b439a32e647d4df82a528e2))
* **niac-packs:** run the packs and the fault scenarios side by side ([#4345](https://github.com/MustardSeedNetworks/seed/issues/4345)) ([f9965c0](https://github.com/MustardSeedNetworks/seed/commit/f9965c069ed6199aeeeab60d8a152853d9359b3c))
* start E2E and build beside the tests and shard the slow jobs (G-70) ([#4313](https://github.com/MustardSeedNetworks/seed/issues/4313)) ([c2c46c4](https://github.com/MustardSeedNetworks/seed/commit/c2c46c497d6bf097e8e8a4f5fa081122e81b2d4e))

## [0.303.0](https://github.com/MustardSeedNetworks/seed/compare/v0.302.0...v0.303.0) (2026-12-21)


### Features

* **install:** open Seed from the app menu with seed open (LS-SEED) ([#4274](https://github.com/MustardSeedNetworks/seed/issues/4274)) ([be88667](https://github.com/MustardSeedNetworks/seed/commit/be88667fe1c242b474708950bfc700abde99ba1d))
* **install:** ship the Windows MSI and the first-run setup link (FR-F3) ([#4259](https://github.com/MustardSeedNetworks/seed/issues/4259)) ([dd3e6e1](https://github.com/MustardSeedNetworks/seed/commit/dd3e6e1393877e115e2e069cb1093ff58bce91d6))
* **update:** update modes, release notes, rollback and the shared first-run wizard ([#4277](https://github.com/MustardSeedNetworks/seed/issues/4277)) ([4f3c9ca](https://github.com/MustardSeedNetworks/seed/commit/4f3c9ca58b73d9970cd674d4abf9639017bd3d3b))


### Bug Fixes

* **api:** keep test servers off the host's license and the service's Wi-Fi helper socket ([#4269](https://github.com/MustardSeedNetworks/seed/issues/4269)) ([e48aa6d](https://github.com/MustardSeedNetworks/seed/commit/e48aa6d37d2fa034e2e9acb76428715dc9280b55))
* **deps:** update frontend dependencies ([#4287](https://github.com/MustardSeedNetworks/seed/issues/4287)) ([569b1ce](https://github.com/MustardSeedNetworks/seed/commit/569b1ce5c0f07623e634f636349868645491f7f9))
* **e2e:** give the test daemon a data directory of its own ([#4265](https://github.com/MustardSeedNetworks/seed/issues/4265)) ([ccab766](https://github.com/MustardSeedNetworks/seed/commit/ccab766eed45fe678e883d118d9a8e20f06dae96)), closes [#4258](https://github.com/MustardSeedNetworks/seed/issues/4258)
* **jobs:** register job kinds after the use-cases they bind, and log a panic's stack ([#4264](https://github.com/MustardSeedNetworks/seed/issues/4264)) ([8addc4d](https://github.com/MustardSeedNetworks/seed/commit/8addc4d21c4e34fe867ec95e4dcf919e2e8d4212))
* **license:** show a key ID in license status and print the key only on --show-token ([#4270](https://github.com/MustardSeedNetworks/seed/issues/4270)) ([a3b7957](https://github.com/MustardSeedNetworks/seed/commit/a3b79570fa6187f02f128ca3140d5b61bf4bff5f))
* **macos:** helper upgrade, dead interface, log spam and hidden scan results (D-SEED-139..142) ([#4260](https://github.com/MustardSeedNetworks/seed/issues/4260)) ([b886d03](https://github.com/MustardSeedNetworks/seed/commit/b886d0387acef2d055ad8a272958537b00f9207c))


### Code Refactoring

* **api:** serve and drain the HTTPS listener through roots httpserver.Start ([#4282](https://github.com/MustardSeedNetworks/seed/issues/4282)) ([e51b560](https://github.com/MustardSeedNetworks/seed/commit/e51b560c2a4bdae4c3043b1449fb71b2f7935bfe))


### Tests

* **acceptance:** prove bad mask and half duplex against NIAC 0.154 ([#4278](https://github.com/MustardSeedNetworks/seed/issues/4278)) ([f1dff4b](https://github.com/MustardSeedNetworks/seed/commit/f1dff4bc3617073cb9c089fd65f9de23f765e6b5))
* **api:** mint one session per route sweep, not one per subtest ([#4267](https://github.com/MustardSeedNetworks/seed/issues/4267)) ([8cc1a7a](https://github.com/MustardSeedNetworks/seed/commit/8cc1a7ac9d975b1963717eac7bd46bab06e5c1fc)), closes [#4261](https://github.com/MustardSeedNetworks/seed/issues/4261)


### Continuous Integration

* bound the Windows Service step's msiexec and seed.exe waits ([#4280](https://github.com/MustardSeedNetworks/seed/issues/4280)) ([b26b74f](https://github.com/MustardSeedNetworks/seed/commit/b26b74f5fb793546594475687e2287ceb6912eee))
* drop the common:table. i18n allowlist now the shared checker counts ui-shared's keys ([#4263](https://github.com/MustardSeedNetworks/seed/issues/4263)) ([4cf956e](https://github.com/MustardSeedNetworks/seed/commit/4cf956e64391af08efb91038ad3423e6bebb80d6))
* scan for secrets with the fleet's reusable gitleaks workflow ([#4279](https://github.com/MustardSeedNetworks/seed/issues/4279)) ([482b017](https://github.com/MustardSeedNetworks/seed/commit/482b01722ec7df486d38216e2c38a28004d44eee))


### Miscellaneous

* **deps:** lock file maintenance ([#4294](https://github.com/MustardSeedNetworks/seed/issues/4294)) ([cc71acf](https://github.com/MustardSeedNetworks/seed/commit/cc71acf9129615855d2d24bdfeb79e99d5f4032c))
* **deps:** update dependency zizmor to v1.33.1 ([#4288](https://github.com/MustardSeedNetworks/seed/issues/4288)) ([6ee1bdc](https://github.com/MustardSeedNetworks/seed/commit/6ee1bdcb9b78c04073b712d86082842109ad4412))
* **deps:** update github actions ([#4286](https://github.com/MustardSeedNetworks/seed/issues/4286)) ([7fd8476](https://github.com/MustardSeedNetworks/seed/commit/7fd8476d1daaf4d6d908742ee4a589fe68b816ae))
* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.16.0 ([#4290](https://github.com/MustardSeedNetworks/seed/issues/4290)) ([9159778](https://github.com/MustardSeedNetworks/seed/commit/9159778f39706c4e17ba90781f939a88b7582179))
* **deps:** update mustardseednetworks/.github action to v1.21.0 ([#4275](https://github.com/MustardSeedNetworks/seed/issues/4275)) ([ba8134b](https://github.com/MustardSeedNetworks/seed/commit/ba8134b9c784fc262716eecc7b63686b8767492a))
* **deps:** update mustardseednetworks/.github action to v1.22.0 ([#4281](https://github.com/MustardSeedNetworks/seed/issues/4281)) ([9393f8c](https://github.com/MustardSeedNetworks/seed/commit/9393f8c4f535009c9191d87cd42e2519679a94f6))
* **deps:** update node.js to v26.15.0 ([#4291](https://github.com/MustardSeedNetworks/seed/issues/4291)) ([6a3b2a3](https://github.com/MustardSeedNetworks/seed/commit/6a3b2a3080f759bd18a498e43dc1d4fa07235a83))

## [0.302.0](https://github.com/MustardSeedNetworks/seed/compare/v0.301.1...v0.302.0) (2026-12-20)


### Features

* adopt the shared roots mechanisms and the setup gate ([#4248](https://github.com/MustardSeedNetworks/seed/issues/4248)) ([5a86fad](https://github.com/MustardSeedNetworks/seed/commit/5a86fad2671cc21a3b03bdb8f9d55f6f7d67e15d))
* **anomaly:** raise a bad subnet mask and an SNMPv3 agent that answers a community ([#4251](https://github.com/MustardSeedNetworks/seed/issues/4251)) ([e81f1e5](https://github.com/MustardSeedNetworks/seed/commit/e81f1e500b70e38f78186295fe66ed9496b6c2ff))
* list sibling Mustard Seed apps in the rail (SW-SEED) ([#4256](https://github.com/MustardSeedNetworks/seed/issues/4256)) ([cee8fad](https://github.com/MustardSeedNetworks/seed/commit/cee8fad1dab583675854813b180e8dedd6ab19b8))
* **ui:** adopt the ui-shared shell kit (F-63, F-65, F-69, F-70) ([#4246](https://github.com/MustardSeedNetworks/seed/issues/4246)) ([4b014df](https://github.com/MustardSeedNetworks/seed/commit/4b014dfc1027641a5acf52ac9819e27a211b6687))


### Bug Fixes

* **ui:** keep the default profile and empty device-config lists working, and sweep every page with work in flight ([#4254](https://github.com/MustardSeedNetworks/seed/issues/4254)) ([4f5724c](https://github.com/MustardSeedNetworks/seed/commit/4f5724c8da3dece3de21730ace2e28bd2981203e))


### Continuous Integration

* adopt shared setup composites and repo-check tools (.github v1.19.7) ([#4243](https://github.com/MustardSeedNetworks/seed/issues/4243)) ([efd6030](https://github.com/MustardSeedNetworks/seed/commit/efd60308e47727de21634dfddebc398142f8bc1a))
* cancel PR runs only on push, lint install.ps1 offline and warm main's caches ([#4253](https://github.com/MustardSeedNetworks/seed/issues/4253)) ([3e9eddb](https://github.com/MustardSeedNetworks/seed/commit/3e9eddb00492b6dd1c0cc52a4ae28b1d180c1611))
* pin .github v1.19.8 ([#4250](https://github.com/MustardSeedNetworks/seed/issues/4250)) ([6440179](https://github.com/MustardSeedNetworks/seed/commit/6440179f86111330ada93660eb0b7cc29a4d7deb))


### Miscellaneous

* **deps:** update mustardseednetworks/.github action to v1.20.0 ([#4244](https://github.com/MustardSeedNetworks/seed/issues/4244)) ([b60b5d2](https://github.com/MustardSeedNetworks/seed/commit/b60b5d2bda114b8cddcf62c227b0104fe31bc8fa))

## [0.301.1](https://github.com/MustardSeedNetworks/seed/compare/v0.301.0...v0.301.1) (2026-12-19)


### Bug Fixes

* **setup:** shared 503 when the setup code cannot be written ([#4237](https://github.com/MustardSeedNetworks/seed/issues/4237)) ([678f560](https://github.com/MustardSeedNetworks/seed/commit/678f5608b3d157618e296ae2aef005a738db9132))
* **users:** revoke API tokens when an account is deactivated ([#4238](https://github.com/MustardSeedNetworks/seed/issues/4238)) ([70d49d1](https://github.com/MustardSeedNetworks/seed/commit/70d49d12c00abcac2dce158a4ae7d059b880dedd))


### Code Refactoring

* import roots instead of foundation ([#4241](https://github.com/MustardSeedNetworks/seed/issues/4241)) ([9d30b3b](https://github.com/MustardSeedNetworks/seed/commit/9d30b3b18b0d412f74fb03c56c07f9aa360d5356)), closes [#4240](https://github.com/MustardSeedNetworks/seed/issues/4240)

## [0.301.0](https://github.com/MustardSeedNetworks/seed/compare/v0.300.0...v0.301.0) (2026-12-18)


### ⚠ BREAKING CHANGES

* **wifi:** adopt foundation v0.55.0 dot11 and nl80211 (D-SEED-137) ([#4225](https://github.com/MustardSeedNetworks/seed/issues/4225))

### Features

* **setup:** serve the shared first-run and recovery contract ([#4230](https://github.com/MustardSeedNetworks/seed/issues/4230)) ([486ee40](https://github.com/MustardSeedNetworks/seed/commit/486ee407c3e2ddcbe02fe855a76f172bcde7d69d))


### Bug Fixes

* **auth:** a deactivated user signs in by no path ([#4227](https://github.com/MustardSeedNetworks/seed/issues/4227)) ([d509126](https://github.com/MustardSeedNetworks/seed/commit/d509126285cd4d3fe0f6007492670203fca2b353))
* **users:** keep deleted admins deleted and allow reactivation ([#4235](https://github.com/MustardSeedNetworks/seed/issues/4235)) ([9cf8b39](https://github.com/MustardSeedNetworks/seed/commit/9cf8b39bb805b8cc134b98e13a2d7e36175c2a91))


### Code Refactoring

* **ui:** import shared components from the foundation package ([#4234](https://github.com/MustardSeedNetworks/seed/issues/4234)) ([6e2eb99](https://github.com/MustardSeedNetworks/seed/commit/6e2eb99f572362e6e00a0310ca60a3c9f48e25c5)), closes [#4233](https://github.com/MustardSeedNetworks/seed/issues/4233)
* **wifi:** adopt foundation v0.55.0 dot11 and nl80211 (D-SEED-137) ([#4225](https://github.com/MustardSeedNetworks/seed/issues/4225)) ([9091cb4](https://github.com/MustardSeedNetworks/seed/commit/9091cb435dc203fca6e374245fc6570de77d8c2e))


### Continuous Integration

* drop Semgrep and document the same-day release override ([#4224](https://github.com/MustardSeedNetworks/seed/issues/4224)) ([7d15203](https://github.com/MustardSeedNetworks/seed/commit/7d1520360c856c82b358be154c6a28d2a3484eb6)), closes [#4223](https://github.com/MustardSeedNetworks/seed/issues/4223)
* pin every .github ref to the v1.16.3 release ([#4229](https://github.com/MustardSeedNetworks/seed/issues/4229)) ([1316034](https://github.com/MustardSeedNetworks/seed/commit/13160341024d8f4700d1077e7eb34c1d1ec93753))
* pull goreleaser-cross from the ghcr.io mirror ([#4221](https://github.com/MustardSeedNetworks/seed/issues/4221)) ([462fbb3](https://github.com/MustardSeedNetworks/seed/commit/462fbb3fb553ea107c35e0c81eb337eb1104dde2))
* run the output-escaping gate from the shared repo checks ([#4232](https://github.com/MustardSeedNetworks/seed/issues/4232)) ([535ab39](https://github.com/MustardSeedNetworks/seed/commit/535ab39f46dd253aa1df75708e810b8362fb42be))


### Miscellaneous

* **deps:** update mustardseednetworks/.github action to v1.19.4 ([#4236](https://github.com/MustardSeedNetworks/seed/issues/4236)) ([7fd57f7](https://github.com/MustardSeedNetworks/seed/commit/7fd57f72e53bea65724de4e84654fe537e62c560))

## [0.300.0](https://github.com/MustardSeedNetworks/seed/compare/v0.299.0...v0.300.0) (2026-12-17)


### ⚠ BREAKING CHANGES

* adopt foundation v0.54.0 shared mechanisms (D-SEED-137) ([#4220](https://github.com/MustardSeedNetworks/seed/issues/4220))
* **auth:** adopt foundation session and totp ([#4219](https://github.com/MustardSeedNetworks/seed/issues/4219))

### Features

* **anomaly:** raise duplicate IP and rogue DHCP as wired anomalies ([#4209](https://github.com/MustardSeedNetworks/seed/issues/4209)) ([ab9297e](https://github.com/MustardSeedNetworks/seed/commit/ab9297ed48055d378ae58de8acfd7496fb51b91b))
* **api:** serve unauthenticated /health/live and /health/ready probes ([#4216](https://github.com/MustardSeedNetworks/seed/issues/4216)) ([56b4a32](https://github.com/MustardSeedNetworks/seed/commit/56b4a32a567bd1c7e5a93d1c6824a01b644577cc))
* **auth:** admit single sign-on by OpenID Connect group mapping ([#4159](https://github.com/MustardSeedNetworks/seed/issues/4159)) ([e4730ca](https://github.com/MustardSeedNetworks/seed/commit/e4730cabe765417a5a27a59c36fbf7f801e5ae56))
* **interfaces:** administrator approves a host interface in one click ([#4208](https://github.com/MustardSeedNetworks/seed/issues/4208)) ([aaf8c6f](https://github.com/MustardSeedNetworks/seed/commit/aaf8c6f010aed926a2ebe3e346f7f0690a262f54))
* **update:** opt-in update check, notice and install ([#4207](https://github.com/MustardSeedNetworks/seed/issues/4207)) ([ca197fb](https://github.com/MustardSeedNetworks/seed/commit/ca197fb7133d5d3d27e2c75392ef85c1ab882ebf))


### Code Refactoring

* adopt foundation v0.54.0 shared mechanisms (D-SEED-137) ([#4220](https://github.com/MustardSeedNetworks/seed/issues/4220)) ([b41adfc](https://github.com/MustardSeedNetworks/seed/commit/b41adfc8abee70957ba68df21de50c5747a37da3))
* **api:** key every client address on foundation ClientIP ([#4214](https://github.com/MustardSeedNetworks/seed/issues/4214)) ([8cf3225](https://github.com/MustardSeedNetworks/seed/commit/8cf3225907518ba33491fe11a7c1abcef6e27685))
* **auth:** adopt foundation session and totp ([#4219](https://github.com/MustardSeedNetworks/seed/issues/4219)) ([a54f8d5](https://github.com/MustardSeedNetworks/seed/commit/a54f8d5c7673b86fb8f2a73ce74dc31b80e43689))
* **support:** delegate bundle redaction to foundation redact ([#4212](https://github.com/MustardSeedNetworks/seed/issues/4212)) ([1b1e283](https://github.com/MustardSeedNetworks/seed/commit/1b1e283b349fafe96b7ef1046e01be53d8ee583e))
* **ui:** run passkey ceremonies through auth-ui webauthn ([#4211](https://github.com/MustardSeedNetworks/seed/issues/4211)) ([89ecb85](https://github.com/MustardSeedNetworks/seed/commit/89ecb853532d6510b39a6cfc58270981f6f0facd))

## [0.299.0](https://github.com/MustardSeedNetworks/seed/compare/v0.298.2...v0.299.0) (2026-12-16)


### Features

* **api:** restart seed from settings, in place, behind the step-up ([#4188](https://github.com/MustardSeedNetworks/seed/issues/4188)) ([f0b75ac](https://github.com/MustardSeedNetworks/seed/commit/f0b75acea87f7c48536afaa8779520ce002ac4ff)), closes [#4163](https://github.com/MustardSeedNetworks/seed/issues/4163)
* **autotest:** add the AutoTest page with fix links, re-test and an unknown outcome ([#4180](https://github.com/MustardSeedNetworks/seed/issues/4180)) ([f0ff8c4](https://github.com/MustardSeedNetworks/seed/commit/f0ff8c4591ef54ac9b7342d1f68c03c91e79def5))
* **setup:** let the operator choose the admin username ([#4157](https://github.com/MustardSeedNetworks/seed/issues/4157)) ([db79e05](https://github.com/MustardSeedNetworks/seed/commit/db79e05e3d7471345c981219e1b450fc6c90ca58))
* **ui:** setup and recovery pages show the exact host command per os ([#4181](https://github.com/MustardSeedNetworks/seed/issues/4181)) ([910a079](https://github.com/MustardSeedNetworks/seed/commit/910a0794b81f4387d76209ccac8c69e222457f28))
* **ui:** trust seed's certificate from the browser ([#4177](https://github.com/MustardSeedNetworks/seed/issues/4177)) ([7231388](https://github.com/MustardSeedNetworks/seed/commit/72313888c792fa665809a74f3244251cef85ef0b))
* **wifi:** read link noise, SNR, band, width, rates and retries ([#4205](https://github.com/MustardSeedNetworks/seed/issues/4205)) ([ced34b9](https://github.com/MustardSeedNetworks/seed/commit/ced34b9c71ddb9f9ba6232ea6f7eaff0d2e19cd9))


### Bug Fixes

* **ci:** pass the App secrets to the merge-queue ejection guard ([#4179](https://github.com/MustardSeedNetworks/seed/issues/4179)) ([7c97101](https://github.com/MustardSeedNetworks/seed/commit/7c97101a6342b46a158ce72106a2f26473ba597a))
* **cli:** resolve the installed service's config from any shell ([#4158](https://github.com/MustardSeedNetworks/seed/issues/4158)) ([c77f1e0](https://github.com/MustardSeedNetworks/seed/commit/c77f1e03cf81962ec1ef89f48fd01b8d4c4beaf3))
* **deps:** update dependency @hookform/resolvers to v7 ([#3814](https://github.com/MustardSeedNetworks/seed/issues/3814)) ([059840f](https://github.com/MustardSeedNetworks/seed/commit/059840fa725ded689521e2f000b39f05c218eb68))
* **ui:** open the live event stream only when the licence includes it ([#4200](https://github.com/MustardSeedNetworks/seed/issues/4200)) ([061e6a5](https://github.com/MustardSeedNetworks/seed/commit/061e6a59d83b117b1c0f9f182e6e5b882fbeb4fd))


### Tests

* **e2e:** cut render-only specs, merge duplicates, fix timed waits ([#4199](https://github.com/MustardSeedNetworks/seed/issues/4199)) ([a163fc1](https://github.com/MustardSeedNetworks/seed/commit/a163fc1b539625576d0903531baa84f80e700f23))
* **snmp:** assert the baseline conditions NIAC's manifest declares ([#4138](https://github.com/MustardSeedNetworks/seed/issues/4138)) ([de0472f](https://github.com/MustardSeedNetworks/seed/commit/de0472ff5b9119c8b73a31f975cc5ca3f70fe8d3)), closes [#4130](https://github.com/MustardSeedNetworks/seed/issues/4130)
* **ui:** click every control on every page, and fix what it found ([#4160](https://github.com/MustardSeedNetworks/seed/issues/4160)) ([bafb740](https://github.com/MustardSeedNetworks/seed/commit/bafb740861d631bc870320f3af7219caa521252c))


### Continuous Integration

* **checks:** run the Playwright pin check on every PR ([#4185](https://github.com/MustardSeedNetworks/seed/issues/4185)) ([be1b40d](https://github.com/MustardSeedNetworks/seed/commit/be1b40d3195e86bf6cd5468a9d4596e016d76394)), closes [#4184](https://github.com/MustardSeedNetworks/seed/issues/4184)
* **gates:** run race and E2E on PRs that touch CI, E2E or shared UI ([#4187](https://github.com/MustardSeedNetworks/seed/issues/4187)) ([0d1ff44](https://github.com/MustardSeedNetworks/seed/commit/0d1ff44f9a17e1048e984f9655ea23c2bc9fff10)), closes [#4186](https://github.com/MustardSeedNetworks/seed/issues/4186)
* **niac-packs:** pin the NIAC release the nightly installs ([#4195](https://github.com/MustardSeedNetworks/seed/issues/4195)) ([ea5641f](https://github.com/MustardSeedNetworks/seed/commit/ea5641f6c28a7eb4c5ba1b59c2835bff964b3e08)), closes [#4193](https://github.com/MustardSeedNetworks/seed/issues/4193)
* **release:** move the jq note back beside its gh pr list call ([#4202](https://github.com/MustardSeedNetworks/seed/issues/4202)) ([830c8a3](https://github.com/MustardSeedNetworks/seed/commit/830c8a3f2b6d235d499c21c40499ed5d16543a16))
* **release:** release at most once a day and skip CodeQL/License on release PRs ([#4190](https://github.com/MustardSeedNetworks/seed/issues/4190)) ([4bc2c8e](https://github.com/MustardSeedNetworks/seed/commit/4bc2c8e28c56bd3dcef375dbf7487e58c97d2c10))
* remove Main Retry and override glob past the vulnerable range ([#4194](https://github.com/MustardSeedNetworks/seed/issues/4194)) ([7a68637](https://github.com/MustardSeedNetworks/seed/commit/7a68637da7faf04b2d97c7e4214bbef934f07616)), closes [#4192](https://github.com/MustardSeedNetworks/seed/issues/4192)


### Miscellaneous

* **deps:** lock file maintenance ([#4116](https://github.com/MustardSeedNetworks/seed/issues/4116)) ([b09e848](https://github.com/MustardSeedNetworks/seed/commit/b09e8480cc43b4be31abe5cbc44d8008dd8addd1))
* **deps:** update crazy-max/ghaction-github-labeler action to v7 ([#4128](https://github.com/MustardSeedNetworks/seed/issues/4128)) ([e5f73c0](https://github.com/MustardSeedNetworks/seed/commit/e5f73c036eaf8602f64398aa40fd26d536552db4))
* **deps:** update dependency @testing-library/jest-dom to v8 ([#3894](https://github.com/MustardSeedNetworks/seed/issues/3894)) ([5093874](https://github.com/MustardSeedNetworks/seed/commit/50938745c885354187553d623390d9780294effd))
* **deps:** update Go modules and npm minors and patches ([#4206](https://github.com/MustardSeedNetworks/seed/issues/4206)) ([aef8dea](https://github.com/MustardSeedNetworks/seed/commit/aef8dea57e0eb36bd69fea0819d62d8b2b358439))
* **deps:** update i18next to v27 and react-i18next to v18 ([#4204](https://github.com/MustardSeedNetworks/seed/issues/4204)) ([b768fe4](https://github.com/MustardSeedNetworks/seed/commit/b768fe46ed483ca49b6d947754e7c52c8b841696))

## [0.298.2](https://github.com/MustardSeedNetworks/seed/compare/v0.298.1...v0.298.2) (2026-12-15)


### Bug Fixes

* **anomaly:** judge net-snmp memory without buffers and page cache ([#4129](https://github.com/MustardSeedNetworks/seed/issues/4129)) ([49a7c89](https://github.com/MustardSeedNetworks/seed/commit/49a7c89f43325df84657dbf656c7e67f510afa1c))


### Miscellaneous

* **deps:** bump foundation to v0.49.0 and auth-ui to 0.7.0 ([#4167](https://github.com/MustardSeedNetworks/seed/issues/4167)) ([c2b6cc6](https://github.com/MustardSeedNetworks/seed/commit/c2b6cc68cf81b6dd91052ce0e029ee09d27ecc2e)), closes [#4162](https://github.com/MustardSeedNetworks/seed/issues/4162)

## [0.298.1](https://github.com/MustardSeedNetworks/seed/compare/v0.298.0...v0.298.1) (2026-12-14)


### Bug Fixes

* **netif:** read no driver counters on an interface that keeps none ([#4171](https://github.com/MustardSeedNetworks/seed/issues/4171)) ([b01229e](https://github.com/MustardSeedNetworks/seed/commit/b01229ef0258907c73e834b47eeab5216eeb0b20)), closes [#4170](https://github.com/MustardSeedNetworks/seed/issues/4170)

## [0.298.0](https://github.com/MustardSeedNetworks/seed/compare/v0.297.5...v0.298.0) (2026-12-14)


### Features

* **metrics:** prometheus export at GET /api/v1/metrics ([#4143](https://github.com/MustardSeedNetworks/seed/issues/4143)) ([bdd0bc4](https://github.com/MustardSeedNetworks/seed/commit/bdd0bc45eab5dd9e952d3201a665878f184c713f))
* **snmp:** raise a half-duplex Ethernet port as an anomaly (S6-3) ([#4142](https://github.com/MustardSeedNetworks/seed/issues/4142)) ([5c07139](https://github.com/MustardSeedNetworks/seed/commit/5c07139191b3536738e10982b2e5cd14df20eb38))


### Bug Fixes

* **capture:** reopen a live capture after a link drop and report it (D-SEED-129) ([#4135](https://github.com/MustardSeedNetworks/seed/issues/4135)) ([f812cc5](https://github.com/MustardSeedNetworks/seed/commit/f812cc5ed0b8b8bb839c95c474a4afc866b117b4))
* **niac:** stop naming retired NIAC scenarios in the acceptance harnesses ([#4140](https://github.com/MustardSeedNetworks/seed/issues/4140)) ([6131413](https://github.com/MustardSeedNetworks/seed/commit/613141301048c79b7cf40820a7d90c3752b0d53b)), closes [#4139](https://github.com/MustardSeedNetworks/seed/issues/4139)


### Tests

* **api:** wait for the reload to be audited as sent before cancelling it ([#4169](https://github.com/MustardSeedNetworks/seed/issues/4169)) ([1f22d92](https://github.com/MustardSeedNetworks/seed/commit/1f22d92dd8d32dc4a4d7d19878b49cc18c3ab268)), closes [#4168](https://github.com/MustardSeedNetworks/seed/issues/4168)


### Miscellaneous

* **docs:** format README and SECURITY tables with Biome ([#4134](https://github.com/MustardSeedNetworks/seed/issues/4134)) ([e255b36](https://github.com/MustardSeedNetworks/seed/commit/e255b36ba74cb9517ff679ae5d255d27d8613f97)), closes [#4133](https://github.com/MustardSeedNetworks/seed/issues/4133)

## [0.297.5](https://github.com/MustardSeedNetworks/seed/compare/v0.297.4...v0.297.5) (2026-12-13)


### Miscellaneous

* **deps:** update dependency lint-staged to v17.7.0 ([#4126](https://github.com/MustardSeedNetworks/seed/issues/4126)) ([c1a5bf3](https://github.com/MustardSeedNetworks/seed/commit/c1a5bf35ee21c992d2dd28fe428d87fe44628753))

## [0.297.4](https://github.com/MustardSeedNetworks/seed/compare/v0.297.3...v0.297.4) (2026-12-13)


### Bug Fixes

* **deps:** update fontsource monorepo ([#4124](https://github.com/MustardSeedNetworks/seed/issues/4124)) ([9020884](https://github.com/MustardSeedNetworks/seed/commit/9020884fae736a10e96aec89b1de95a8f2152b42))

## [0.297.3](https://github.com/MustardSeedNetworks/seed/compare/v0.297.2...v0.297.3) (2026-12-13)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.6 ([#4123](https://github.com/MustardSeedNetworks/seed/issues/4123)) ([6995de5](https://github.com/MustardSeedNetworks/seed/commit/6995de5e36a1cfba492b8a6ebbc0a14cec41e086))
* **deps:** update dependency react-hook-form to v7.93.0 ([#4120](https://github.com/MustardSeedNetworks/seed/issues/4120)) ([c1eff84](https://github.com/MustardSeedNetworks/seed/commit/c1eff84aa0eca40c986db8e9cff24fe1168b9f64))


### Miscellaneous

* **deps:** update goreleaser/goreleaser-cross docker tag to v1.27.3-6-v2.20.5 ([#4122](https://github.com/MustardSeedNetworks/seed/issues/4122)) ([2f9a9db](https://github.com/MustardSeedNetworks/seed/commit/2f9a9db935e83fe97aa871be7844bab43440a40b))

## [0.297.2](https://github.com/MustardSeedNetworks/seed/compare/v0.297.1...v0.297.2) (2026-12-12)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.5 ([#4119](https://github.com/MustardSeedNetworks/seed/issues/4119)) ([95f3b8b](https://github.com/MustardSeedNetworks/seed/commit/95f3b8b8c33138c6ee4dcacfdea48df524a8c852))
* **deps:** update dependency lucide-react to v1.88.0 ([#4118](https://github.com/MustardSeedNetworks/seed/issues/4118)) ([507413e](https://github.com/MustardSeedNetworks/seed/commit/507413ee7eea88f4a8e5de484de704f7dfc84436))


### Miscellaneous

* **deps:** update dependency msw to v3.0.9 ([#4115](https://github.com/MustardSeedNetworks/seed/issues/4115)) ([81cb3b7](https://github.com/MustardSeedNetworks/seed/commit/81cb3b74ff963d201cba9c7c2c45ef1c6efe98b8))

## [0.297.1](https://github.com/MustardSeedNetworks/seed/compare/v0.297.0...v0.297.1) (2026-12-12)


### Miscellaneous

* **deps:** lock file maintenance ([#4113](https://github.com/MustardSeedNetworks/seed/issues/4113)) ([eb4ebcd](https://github.com/MustardSeedNetworks/seed/commit/eb4ebcd2bffe197030fb44a3e0e550be87c8b097))

## [0.297.0](https://github.com/MustardSeedNetworks/seed/compare/v0.296.0...v0.297.0) (2026-12-11)


### Features

* **alerts:** raise ip.duplicate and dhcp.rogue_server alerts ([#4085](https://github.com/MustardSeedNetworks/seed/issues/4085)) ([7ee7371](https://github.com/MustardSeedNetworks/seed/commit/7ee7371f9a383c9828cf6111a4e8fb15b095ff03))
* **anomaly:** bridge all nine SNMP anomalies and retire the pipeline's duplicate rules ([#4095](https://github.com/MustardSeedNetworks/seed/issues/4095)) ([d38044f](https://github.com/MustardSeedNetworks/seed/commit/d38044fff0e0834be29836bfff49815cfc5f1db8)), closes [#4077](https://github.com/MustardSeedNetworks/seed/issues/4077)


### Bug Fixes

* **acceptance:** author the probe-fault resolver as domain_name_servers ([#4105](https://github.com/MustardSeedNetworks/seed/issues/4105)) ([7ddb93e](https://github.com/MustardSeedNetworks/seed/commit/7ddb93e604bfb073bd7cd0f96f36f826f49c1d5f)), closes [#4104](https://github.com/MustardSeedNetworks/seed/issues/4104)
* **deps:** update dependency @tanstack/react-virtual to v3.14.32 ([#4108](https://github.com/MustardSeedNetworks/seed/issues/4108)) ([faf4bd4](https://github.com/MustardSeedNetworks/seed/commit/faf4bd4c4e4f3bdb019aee860a2dff9a8c3edc11))
* **deps:** update dependency lucide-react to v1.87.0 ([#4101](https://github.com/MustardSeedNetworks/seed/issues/4101)) ([01c2eb4](https://github.com/MustardSeedNetworks/seed/commit/01c2eb40743a3f723af00077d18334d15887c78f))
* **deps:** update module golang.org/x/net to v0.64.0 [security] ([#4106](https://github.com/MustardSeedNetworks/seed/issues/4106)) ([b25e6d5](https://github.com/MustardSeedNetworks/seed/commit/b25e6d59edac865904a180f7fb940e3ab9d60fba))
* **deps:** update module golang.org/x/sys to v0.51.0 ([#4102](https://github.com/MustardSeedNetworks/seed/issues/4102)) ([e761663](https://github.com/MustardSeedNetworks/seed/commit/e7616636195541d867f82554e1dddbfbf7a48376))


### Tests

* **niac:** assert each bridged SNMP anomaly raises one alert that resolves after the clear ([#4083](https://github.com/MustardSeedNetworks/seed/issues/4083)) ([81f9c05](https://github.com/MustardSeedNetworks/seed/commit/81f9c05d66cce3ebd8f2aca0357123bf2a2e73a0)), closes [#4077](https://github.com/MustardSeedNetworks/seed/issues/4077)


### Miscellaneous

* **deps:** lock file maintenance ([#4103](https://github.com/MustardSeedNetworks/seed/issues/4103)) ([991a77c](https://github.com/MustardSeedNetworks/seed/commit/991a77cbc11c10eb4b78a8e187ae58291f90b625))
* **deps:** lock file maintenance ([#4109](https://github.com/MustardSeedNetworks/seed/issues/4109)) ([e960fe0](https://github.com/MustardSeedNetworks/seed/commit/e960fe0cd6fa22bea7383cb0c5c11b9d979e571c))
* **deps:** lock file maintenance ([#4112](https://github.com/MustardSeedNetworks/seed/issues/4112)) ([95c1edf](https://github.com/MustardSeedNetworks/seed/commit/95c1edf391cabf5d2e4a30665f7fa45000d8277a))
* **deps:** update dependency @babel/core to v7.29.17 ([#4098](https://github.com/MustardSeedNetworks/seed/issues/4098)) ([a8c8637](https://github.com/MustardSeedNetworks/seed/commit/a8c8637db828e05f1f454d5cf6b41921cdcd781f))
* **deps:** update dependency @biomejs/biome to v2.6.10 ([#4107](https://github.com/MustardSeedNetworks/seed/issues/4107)) ([97af655](https://github.com/MustardSeedNetworks/seed/commit/97af65535a4beaabb2ce9d53ca2a804adf612786))
* **deps:** update dependency @vitejs/plugin-react to v6.3.1 ([#4099](https://github.com/MustardSeedNetworks/seed/issues/4099)) ([21d859f](https://github.com/MustardSeedNetworks/seed/commit/21d859ffa1a442e4d7d1c68a490316b78cb5d590))
* **deps:** update goreleaser/goreleaser-cross docker tag to v1.27.3-5-v2.20.4 ([#4110](https://github.com/MustardSeedNetworks/seed/issues/4110)) ([2e60006](https://github.com/MustardSeedNetworks/seed/commit/2e60006afa47a4ba35dcedcc531fecfdb21e7dcb))
* **deps:** update pre-commit hook koalaman/shellcheck-precommit to v0.12.0 ([#4100](https://github.com/MustardSeedNetworks/seed/issues/4100)) ([8e1b4bf](https://github.com/MustardSeedNetworks/seed/commit/8e1b4bf244968ce407fd5471e18f752ecc05193d))

## [0.296.0](https://github.com/MustardSeedNetworks/seed/compare/v0.295.1...v0.296.0) (2026-12-09)


### Features

* **anomaly:** raise and auto-resolve an alert for each SNMP anomaly instance ([#4078](https://github.com/MustardSeedNetworks/seed/issues/4078)) ([4b0bdf5](https://github.com/MustardSeedNetworks/seed/commit/4b0bdf53581dd6dfe6a76c60b8b59ae33fd4ae17)), closes [#4077](https://github.com/MustardSeedNetworks/seed/issues/4077)


### Bug Fixes

* **dhcp:** read the Linux fallback lease once bound; renew into the lease seed reads ([#4092](https://github.com/MustardSeedNetworks/seed/issues/4092)) ([6ae864b](https://github.com/MustardSeedNetworks/seed/commit/6ae864bda3a5943a9d8c5b08eb3199b30bd90b96)), closes [#4090](https://github.com/MustardSeedNetworks/seed/issues/4090) [#4091](https://github.com/MustardSeedNetworks/seed/issues/4091)


### Miscellaneous

* **deps:** update frontend toolchain ([#4032](https://github.com/MustardSeedNetworks/seed/issues/4032)) ([95d9800](https://github.com/MustardSeedNetworks/seed/commit/95d9800da9df9d1d8b15f612ecc748e21d8c9c2e))

## [0.295.1](https://github.com/MustardSeedNetworks/seed/compare/v0.295.0...v0.295.1) (2026-12-09)


### Bug Fixes

* **deps:** bump foundation to v0.42.2 (truststore untrusted-cert removal) ([#4088](https://github.com/MustardSeedNetworks/seed/issues/4088)) ([ac732ce](https://github.com/MustardSeedNetworks/seed/commit/ac732ceaca8c85d6d55b34b264faf9ad09495df8))
* **deps:** update dependency lucide-react to v1.86.0 ([#4069](https://github.com/MustardSeedNetworks/seed/issues/4069)) ([511be16](https://github.com/MustardSeedNetworks/seed/commit/511be16290fed54e2d238dbfe965763b6973c100))


### Miscellaneous

* **deps:** lock file maintenance ([#4060](https://github.com/MustardSeedNetworks/seed/issues/4060)) ([e3ae632](https://github.com/MustardSeedNetworks/seed/commit/e3ae63242dd831247d377a9d7f70c4d3042a9812))

## [0.295.0](https://github.com/MustardSeedNetworks/seed/compare/v0.294.0...v0.295.0) (2026-12-09)


### Features

* **poe:** PoE collector and poe.power_lost alert over POWER-ETHERNET-MIB ([#4082](https://github.com/MustardSeedNetworks/seed/issues/4082)) ([8f48dfe](https://github.com/MustardSeedNetworks/seed/commit/8f48dfe4c549b4bff56c13c651ab41956e329d37)), closes [#4081](https://github.com/MustardSeedNetworks/seed/issues/4081)


### Tests

* **niac:** prove NIAC probe-type faults on seed's port tests ([#4080](https://github.com/MustardSeedNetworks/seed/issues/4080)) ([51f5eb6](https://github.com/MustardSeedNetworks/seed/commit/51f5eb62e242b1359098913fa62a144ec4ff54c1))

## [0.294.0](https://github.com/MustardSeedNetworks/seed/compare/v0.293.0...v0.294.0) (2026-12-09)


### Features

* **anomaly:** raise interface, resource, restart and STP problems from SNMP polls ([#4051](https://github.com/MustardSeedNetworks/seed/issues/4051)) ([ce7d3d2](https://github.com/MustardSeedNetworks/seed/commit/ce7d3d2546a7b2dca10811a04aacb6902e1f5db3))
* **deviceconfig:** reload a target onto a staged image (P-D3 slice 5c) ([#4048](https://github.com/MustardSeedNetworks/seed/issues/4048)) ([c65d2b7](https://github.com/MustardSeedNetworks/seed/commit/c65d2b7dc42683db11a95ae5a3864ad272cca2de))
* **performance:** run the speed test and iperf3 as jobs and retire their telemetry routes ([#4053](https://github.com/MustardSeedNetworks/seed/issues/4053)) ([255ffc8](https://github.com/MustardSeedNetworks/seed/commit/255ffc8ca885c2f7909a0c4f2cefd4cf58b6974e))
* **ui:** 24-hour trend on the network cards and vulnerability triage in the report ([#4042](https://github.com/MustardSeedNetworks/seed/issues/4042)) ([438443a](https://github.com/MustardSeedNetworks/seed/commit/438443acf613f986dcf44c274dad8b890efc1d8a))
* **ui:** show the route each router hop holds toward the trace target ([#4054](https://github.com/MustardSeedNetworks/seed/issues/4054)) ([74300f2](https://github.com/MustardSeedNetworks/seed/commit/74300f2bd3ecb967c96e51625006c229f34c5b64))


### Bug Fixes

* **alerts:** word a RAM row's storage alert as memory ([#4056](https://github.com/MustardSeedNetworks/seed/issues/4056)) ([a1f7ae7](https://github.com/MustardSeedNetworks/seed/commit/a1f7ae7dfd9ef2ec3d857f2f2c204e04c6072dbd)), closes [#4039](https://github.com/MustardSeedNetworks/seed/issues/4039)
* **auth:** only an access token authenticates a request ([#4076](https://github.com/MustardSeedNetworks/seed/issues/4076)) ([6b0e481](https://github.com/MustardSeedNetworks/seed/commit/6b0e4813d4c8ad30f056f8982dd7973da70e1090)), closes [#4075](https://github.com/MustardSeedNetworks/seed/issues/4075)
* **ci:** fail the release unless it builds with the go.mod Go version ([#4072](https://github.com/MustardSeedNetworks/seed/issues/4072)) ([#4074](https://github.com/MustardSeedNetworks/seed/issues/4074)) ([82f4f69](https://github.com/MustardSeedNetworks/seed/commit/82f4f695af0c07fdaf56b47aab1825987df564ce))
* **deps:** move to Go 1.27.5 for stdlib CVE-2026-97047 / CVE-2026-97044 ([#4063](https://github.com/MustardSeedNetworks/seed/issues/4063)) ([#4064](https://github.com/MustardSeedNetworks/seed/issues/4064)) ([c481394](https://github.com/MustardSeedNetworks/seed/commit/c481394aeb60ce3e4dcba3ab710ffe8756495388))
* **deps:** update go dependencies ([#4041](https://github.com/MustardSeedNetworks/seed/issues/4041)) ([cf5da63](https://github.com/MustardSeedNetworks/seed/commit/cf5da637e067a580d6c1de84bb7138d541a071a5))
* **deviceconfig:** refuse a Junos reload Seed did not stage (P-D3) ([#4066](https://github.com/MustardSeedNetworks/seed/issues/4066)) ([8ed1f18](https://github.com/MustardSeedNetworks/seed/commit/8ed1f18c73675437ed42b00313a71034cfa52958)), closes [#4065](https://github.com/MustardSeedNetworks/seed/issues/4065)
* **ui:** make the recovery instructions heading an h2 ([#4023](https://github.com/MustardSeedNetworks/seed/issues/4023)) ([c2bb18d](https://github.com/MustardSeedNetworks/seed/commit/c2bb18d312070d0b879bffdf25eb1828f5506ad9))


### Code Refactoring

* **logging:** redact through foundation pkg/redact ([#4044](https://github.com/MustardSeedNetworks/seed/issues/4044)) ([7055cc8](https://github.com/MustardSeedNetworks/seed/commit/7055cc84c00778d4bf5724f703470d2316216f92)), closes [#4029](https://github.com/MustardSeedNetworks/seed/issues/4029)


### Tests

* **discovery:** skip IPv6 loopback ping tests when the host drops loopback ICMP ([#4068](https://github.com/MustardSeedNetworks/seed/issues/4068)) ([c9b0e7b](https://github.com/MustardSeedNetworks/seed/commit/c9b0e7bd68ef0b0c34ea292e3d1d7823ad07a4cf)), closes [#4067](https://github.com/MustardSeedNetworks/seed/issues/4067)
* **niac:** prove the SNMP anomaly rules against NIAC's faults ([#4071](https://github.com/MustardSeedNetworks/seed/issues/4071)) ([d90b85c](https://github.com/MustardSeedNetworks/seed/commit/d90b85c387cb9ad7de204f6bcaa93bd0e78c131e)), closes [#4070](https://github.com/MustardSeedNetworks/seed/issues/4070)
* **niac:** put bad_mask back in the device-fault leg ([#4062](https://github.com/MustardSeedNetworks/seed/issues/4062)) ([82b53d3](https://github.com/MustardSeedNetworks/seed/commit/82b53d39b3288ca16134010fadb065d878d388bd)), closes [#4061](https://github.com/MustardSeedNetworks/seed/issues/4061)


### Miscellaneous

* **deps:** update actions/setup-node action to v7.2.0 ([#4058](https://github.com/MustardSeedNetworks/seed/issues/4058)) ([41dd492](https://github.com/MustardSeedNetworks/seed/commit/41dd492f75ca0a888a2707e3e43b2876e823e5d3))

## [0.293.0](https://github.com/MustardSeedNetworks/seed/compare/v0.292.2...v0.293.0) (2026-12-09)


### Features

* **flows:** drill from a top conversation into its flows ([#4047](https://github.com/MustardSeedNetworks/seed/issues/4047)) ([637c9ac](https://github.com/MustardSeedNetworks/seed/commit/637c9ac4ad7c39f625619e0ef0a542cc030edfca)), closes [#4038](https://github.com/MustardSeedNetworks/seed/issues/4038)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.85.0 ([#4045](https://github.com/MustardSeedNetworks/seed/issues/4045)) ([551f514](https://github.com/MustardSeedNetworks/seed/commit/551f51469ae832f3dc41f3ac83543ad0ccf85a27))


### Code Refactoring

* **api:** rate limiting and client address from foundation ([#4043](https://github.com/MustardSeedNetworks/seed/issues/4043)) ([eb02f3a](https://github.com/MustardSeedNetworks/seed/commit/eb02f3ab48c5e1de6fd408cd07e8f3009a678624))

## [0.292.2](https://github.com/MustardSeedNetworks/seed/compare/v0.292.1...v0.292.2) (2026-12-09)


### Bug Fixes

* **deps:** update dependency tailwind-merge to v3.7.3 ([#4034](https://github.com/MustardSeedNetworks/seed/issues/4034)) ([cb6e403](https://github.com/MustardSeedNetworks/seed/commit/cb6e40368c7daccd290a41521fbf0ea7771feb99))


### Tests

* **niac:** check seed alerts against NIAC device faults ([#4037](https://github.com/MustardSeedNetworks/seed/issues/4037)) ([1259510](https://github.com/MustardSeedNetworks/seed/commit/1259510818b94e1c93689809b8382da07cbd9ace))


### Continuous Integration

* **checks:** run the shared repo checks from .github (G-21) ([#4030](https://github.com/MustardSeedNetworks/seed/issues/4030)) ([735ea9f](https://github.com/MustardSeedNetworks/seed/commit/735ea9fc4733c81d3d33fe4d76046063f8cdd5c8))


### Miscellaneous

* **deps:** adopt foundation v0.38.0 and apierr.WriteJSON ([#4035](https://github.com/MustardSeedNetworks/seed/issues/4035)) ([8add324](https://github.com/MustardSeedNetworks/seed/commit/8add324fea9445b01d49006ec262da122b884658)), closes [#4028](https://github.com/MustardSeedNetworks/seed/issues/4028)
* **deps:** update dependency @chromatic-com/storybook to v5.6.1 ([#4031](https://github.com/MustardSeedNetworks/seed/issues/4031)) ([2db0bdf](https://github.com/MustardSeedNetworks/seed/commit/2db0bdfb314b9b389ca2e0bd70ef24ed6216f858))
* **deps:** update storybook monorepo to v10.6.10 ([#4033](https://github.com/MustardSeedNetworks/seed/issues/4033)) ([044b704](https://github.com/MustardSeedNetworks/seed/commit/044b704188b75c49ebc36a36ca6ef93d55b66265))
* **ui:** enable useAwaitThenable globally ([#4025](https://github.com/MustardSeedNetworks/seed/issues/4025)) ([0ecd3e8](https://github.com/MustardSeedNetworks/seed/commit/0ecd3e8277ad9f2ea8d0360848b78313419d0656))

## [0.292.1](https://github.com/MustardSeedNetworks/seed/compare/v0.292.0...v0.292.1) (2026-12-08)


### Bug Fixes

* **e2e:** give the test daemon its own certificate directory ([#4020](https://github.com/MustardSeedNetworks/seed/issues/4020)) ([835341c](https://github.com/MustardSeedNetworks/seed/commit/835341c4f6cc3bd14826d125e51bcaeb30e97cac))


### Code Refactoring

* **api:** serve /__version through foundation buildinfo and fingerprint via httpserver ([#4016](https://github.com/MustardSeedNetworks/seed/issues/4016)) ([f3cdd69](https://github.com/MustardSeedNetworks/seed/commit/f3cdd69f9c0dbbcc7d16155bad27c5429b0fe37d))

## [0.292.0](https://github.com/MustardSeedNetworks/seed/compare/v0.291.6...v0.292.0) (2026-12-08)


### Features

* **ui:** show every failed primary action with ActionError (UI-SEED-51) ([#4014](https://github.com/MustardSeedNetworks/seed/issues/4014)) ([9a2c9a5](https://github.com/MustardSeedNetworks/seed/commit/9a2c9a56772b49edd6f7353d680f7c0f61b104ad)), closes [#3948](https://github.com/MustardSeedNetworks/seed/issues/3948)


### Bug Fixes

* **discovery:** draw sweep jitter from crypto/rand ([#4019](https://github.com/MustardSeedNetworks/seed/issues/4019)) ([7267e21](https://github.com/MustardSeedNetworks/seed/commit/7267e21764ae8361b1cc8b17dbbdd40d709b3784))

## [0.291.6](https://github.com/MustardSeedNetworks/seed/compare/v0.291.5...v0.291.6) (2026-12-08)


### Bug Fixes

* **api:** every API failure says what happened, why and the next step ([#3998](https://github.com/MustardSeedNetworks/seed/issues/3998)) ([96cd7b8](https://github.com/MustardSeedNetworks/seed/commit/96cd7b83eea1c7f8bb64d43bde7148a0cb73a67f)), closes [#3947](https://github.com/MustardSeedNetworks/seed/issues/3947)

## [0.291.5](https://github.com/MustardSeedNetworks/seed/compare/v0.291.4...v0.291.5) (2026-12-08)


### Documentation

* add make pr-check for the pr-body pre-check ([#3877](https://github.com/MustardSeedNetworks/seed/issues/3877)) ([22a5077](https://github.com/MustardSeedNetworks/seed/commit/22a50778190a2cbe7e908684f00e2ae20f60b5b1))

## [0.291.4](https://github.com/MustardSeedNetworks/seed/compare/v0.291.3...v0.291.4) (2026-12-08)


### Bug Fixes

* **deps:** update frontend toolchain ([#3734](https://github.com/MustardSeedNetworks/seed/issues/3734)) ([a4bdbc9](https://github.com/MustardSeedNetworks/seed/commit/a4bdbc96cc49619fe10f103003055746942a0a05))

## [0.291.3](https://github.com/MustardSeedNetworks/seed/compare/v0.291.2...v0.291.3) (2026-12-08)


### Bug Fixes

* **deps:** update go dependencies ([#3743](https://github.com/MustardSeedNetworks/seed/issues/3743)) ([6f78906](https://github.com/MustardSeedNetworks/seed/commit/6f7890621f08203dc74d04319c109ef9b08684f8))

## [0.291.2](https://github.com/MustardSeedNetworks/seed/compare/v0.291.1...v0.291.2) (2026-12-08)


### Bug Fixes

* **deps:** update dependency tailwind-merge to v3.7.2 ([#4008](https://github.com/MustardSeedNetworks/seed/issues/4008)) ([578636c](https://github.com/MustardSeedNetworks/seed/commit/578636cf6280d7dde5ce7075267e3557dc2df46e))
* **install-ca:** trust only seed's own certificate and remove what was trusted ([#4002](https://github.com/MustardSeedNetworks/seed/issues/4002)) ([25c45d2](https://github.com/MustardSeedNetworks/seed/commit/25c45d260d6beb91f41982a6896fdb5fa1974941)), closes [#3946](https://github.com/MustardSeedNetworks/seed/issues/3946)


### Tests

* **e2e:** sign each Playwright worker in from its own client address ([#4006](https://github.com/MustardSeedNetworks/seed/issues/4006)) ([ec8d465](https://github.com/MustardSeedNetworks/seed/commit/ec8d465be87469c5131faaec09796824808003a8)), closes [#4004](https://github.com/MustardSeedNetworks/seed/issues/4004)


### Miscellaneous

* **deps:** lock file maintenance ([#4009](https://github.com/MustardSeedNetworks/seed/issues/4009)) ([bac6385](https://github.com/MustardSeedNetworks/seed/commit/bac6385a8e2b561a68eff9c7730a2a5a5942f3eb))

## [0.291.1](https://github.com/MustardSeedNetworks/seed/compare/v0.291.0...v0.291.1) (2026-12-07)


### Bug Fixes

* **ci:** run the merge-queue ejection guard on merge_group ([#4001](https://github.com/MustardSeedNetworks/seed/issues/4001)) ([0c9e3c9](https://github.com/MustardSeedNetworks/seed/commit/0c9e3c99c96b5f16b34f4f10553cef210e070711)), closes [#3999](https://github.com/MustardSeedNetworks/seed/issues/3999)


### Miscellaneous

* **deps:** lock file maintenance ([#3972](https://github.com/MustardSeedNetworks/seed/issues/3972)) ([b62672a](https://github.com/MustardSeedNetworks/seed/commit/b62672a6b1cd64c554f7466ba1088563e1c3020e))

## [0.291.0](https://github.com/MustardSeedNetworks/seed/compare/v0.290.17...v0.291.0) (2026-12-07)


### Features

* **install-ca:** trust the installed cert from any directory, offered at install ([#3949](https://github.com/MustardSeedNetworks/seed/issues/3949)) ([b076c2e](https://github.com/MustardSeedNetworks/seed/commit/b076c2efe46a75f49383893d0167077adbd829ee))


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.31 ([#3996](https://github.com/MustardSeedNetworks/seed/issues/3996)) ([8a96c36](https://github.com/MustardSeedNetworks/seed/commit/8a96c3656d6f80e21f6cece5c443d4d77344d647))

## [0.290.17](https://github.com/MustardSeedNetworks/seed/compare/v0.290.16...v0.290.17) (2026-12-07)


### Miscellaneous

* **deps:** update node.js to v26.14.0 ([#3994](https://github.com/MustardSeedNetworks/seed/issues/3994)) ([d414a05](https://github.com/MustardSeedNetworks/seed/commit/d414a053cdbd14c27e5165a2f1c4a24d4c443b91))

## [0.290.16](https://github.com/MustardSeedNetworks/seed/compare/v0.290.15...v0.290.16) (2026-12-07)


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.30 ([#3992](https://github.com/MustardSeedNetworks/seed/issues/3992)) ([4e3722a](https://github.com/MustardSeedNetworks/seed/commit/4e3722a3212df98a62d56455e6dcf50c0fb5fe2c))

## [0.290.15](https://github.com/MustardSeedNetworks/seed/compare/v0.290.14...v0.290.15) (2026-12-07)


### Miscellaneous

* **deps:** update dependency brace-expansion to v5.1.2 ([#3990](https://github.com/MustardSeedNetworks/seed/issues/3990)) ([48591ba](https://github.com/MustardSeedNetworks/seed/commit/48591ba306c83dfde4434a36a2e44711a02b639f))

## [0.290.14](https://github.com/MustardSeedNetworks/seed/compare/v0.290.13...v0.290.14) (2026-12-07)


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.29 ([#3987](https://github.com/MustardSeedNetworks/seed/issues/3987)) ([9358460](https://github.com/MustardSeedNetworks/seed/commit/93584602f53f94561e148256c584768f95431dd9))
* **deps:** update dependency immer to v11.2.14 ([#3989](https://github.com/MustardSeedNetworks/seed/issues/3989)) ([8f94cf1](https://github.com/MustardSeedNetworks/seed/commit/8f94cf1a0ce37d1530341c96e439fa5b4232180d))

## [0.290.13](https://github.com/MustardSeedNetworks/seed/compare/v0.290.12...v0.290.13) (2026-12-06)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.84.0 ([#3986](https://github.com/MustardSeedNetworks/seed/issues/3986)) ([6e4fa91](https://github.com/MustardSeedNetworks/seed/commit/6e4fa91cf532e5a1db805e30adba18b8784acecf))


### Miscellaneous

* **deps:** update commitlint monorepo to v21.3.0 ([#3984](https://github.com/MustardSeedNetworks/seed/issues/3984)) ([b52f3d5](https://github.com/MustardSeedNetworks/seed/commit/b52f3d5be3b3604cec5f0b2a76dcb2a1b6adfc65))

## [0.290.12](https://github.com/MustardSeedNetworks/seed/compare/v0.290.11...v0.290.12) (2026-12-05)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.83.0 ([#3983](https://github.com/MustardSeedNetworks/seed/issues/3983)) ([428cb86](https://github.com/MustardSeedNetworks/seed/commit/428cb86977fa9fe989763311a10ec9bc638f1e59))


### Miscellaneous

* **deps:** update dependency lint-staged to v17.6.3 ([#3981](https://github.com/MustardSeedNetworks/seed/issues/3981)) ([c20e029](https://github.com/MustardSeedNetworks/seed/commit/c20e029c849c5929b40d3a085b44c42772d18e4e))

## [0.290.11](https://github.com/MustardSeedNetworks/seed/compare/v0.290.10...v0.290.11) (2026-12-05)


### Miscellaneous

* **deps:** update dependency @babel/core to v7.29.16 ([#3978](https://github.com/MustardSeedNetworks/seed/issues/3978)) ([81f5753](https://github.com/MustardSeedNetworks/seed/commit/81f575330627f68abe99b3a71f56259a59fb100a))
* **deps:** update dependency @rolldown/plugin-babel to v0.3.2 ([#3980](https://github.com/MustardSeedNetworks/seed/issues/3980)) ([a4bad71](https://github.com/MustardSeedNetworks/seed/commit/a4bad715153e4292cb257b89aec5e4437394a39d))

## [0.290.10](https://github.com/MustardSeedNetworks/seed/compare/v0.290.9...v0.290.10) (2026-12-04)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.82.0 ([#3976](https://github.com/MustardSeedNetworks/seed/issues/3976)) ([08f43f9](https://github.com/MustardSeedNetworks/seed/commit/08f43f9c8c6b0d80325ff321ad9a6a9ecc5b285b))

## [0.290.9](https://github.com/MustardSeedNetworks/seed/compare/v0.290.8...v0.290.9) (2026-12-04)


### Bug Fixes

* **deps:** update dependency immer to v11.2.13 ([#3973](https://github.com/MustardSeedNetworks/seed/issues/3973)) ([ac251fe](https://github.com/MustardSeedNetworks/seed/commit/ac251fe0eb628599aae8709ce78a74d73ba79f8a))


### Miscellaneous

* **deps:** update dependency postcss to v8.5.34 ([#3975](https://github.com/MustardSeedNetworks/seed/issues/3975)) ([c9615ed](https://github.com/MustardSeedNetworks/seed/commit/c9615ed30e698fc58a28bf601a7667bb069dfb22))

## [0.290.8](https://github.com/MustardSeedNetworks/seed/compare/v0.290.7...v0.290.8) (2026-12-03)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.81.0 ([#3971](https://github.com/MustardSeedNetworks/seed/issues/3971)) ([1eddd84](https://github.com/MustardSeedNetworks/seed/commit/1eddd8474d3a9f7b3a54c078baa76d3ec8b5fdb7))


### Miscellaneous

* **deps:** lock file maintenance ([#3968](https://github.com/MustardSeedNetworks/seed/issues/3968)) ([ffaed8c](https://github.com/MustardSeedNetworks/seed/commit/ffaed8c640187b48f1bcb6254ddad9b2a8dea350))
* **deps:** update dependency msw to v3.0.8 ([#3970](https://github.com/MustardSeedNetworks/seed/issues/3970)) ([85f75cb](https://github.com/MustardSeedNetworks/seed/commit/85f75cbbb2fb36d786fffc7782fbcad843c13553))

## [0.290.7](https://github.com/MustardSeedNetworks/seed/compare/v0.290.6...v0.290.7) (2026-12-02)


### Miscellaneous

* **deps:** lock file maintenance ([#3966](https://github.com/MustardSeedNetworks/seed/issues/3966)) ([9d4604b](https://github.com/MustardSeedNetworks/seed/commit/9d4604b75d965690878444feece2e40a2ef00a3d))

## [0.290.6](https://github.com/MustardSeedNetworks/seed/compare/v0.290.5...v0.290.6) (2026-12-02)


### Miscellaneous

* **deps:** lock file maintenance ([#3954](https://github.com/MustardSeedNetworks/seed/issues/3954)) ([60ba4d1](https://github.com/MustardSeedNetworks/seed/commit/60ba4d13f9f7fd3a3e0d77f8297411af9848b121))

## [0.290.5](https://github.com/MustardSeedNetworks/seed/compare/v0.290.4...v0.290.5) (2026-12-02)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.80.0 ([#3964](https://github.com/MustardSeedNetworks/seed/issues/3964)) ([b6a3296](https://github.com/MustardSeedNetworks/seed/commit/b6a32967a93f7525ab4c1ef60dfeb0ff1202ed8c))


### Miscellaneous

* **deps:** update storybook monorepo to v10.6.9 ([#3962](https://github.com/MustardSeedNetworks/seed/issues/3962)) ([7b1810a](https://github.com/MustardSeedNetworks/seed/commit/7b1810aea1c1efb1a8b4fd2dd04fb570cbfe4a0d))

## [0.290.4](https://github.com/MustardSeedNetworks/seed/compare/v0.290.3...v0.290.4) (2026-12-02)


### Miscellaneous

* **deps:** update dependency rollup-plugin-visualizer to v7.3.0 ([#3959](https://github.com/MustardSeedNetworks/seed/issues/3959)) ([dc1dba3](https://github.com/MustardSeedNetworks/seed/commit/dc1dba3b8ede0ae82a6ee07c92561dc498aa1c43))

## [0.290.3](https://github.com/MustardSeedNetworks/seed/compare/v0.290.2...v0.290.3) (2026-12-02)


### Miscellaneous

* **deps:** update dependency fast-uri to v4.2.4 ([#3956](https://github.com/MustardSeedNetworks/seed/issues/3956)) ([78fbf50](https://github.com/MustardSeedNetworks/seed/commit/78fbf50b66ca306d6947825f495397af45fae522))
* **deps:** update github actions ([#3958](https://github.com/MustardSeedNetworks/seed/issues/3958)) ([d4db7d7](https://github.com/MustardSeedNetworks/seed/commit/d4db7d7e4de99caace74338b400f1ad9c4320738))

## [0.290.2](https://github.com/MustardSeedNetworks/seed/compare/v0.290.1...v0.290.2) (2026-12-01)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.4 ([#3951](https://github.com/MustardSeedNetworks/seed/issues/3951)) ([0069aea](https://github.com/MustardSeedNetworks/seed/commit/0069aea0fed7aef9cd9b78cffbc2c02e5c34ce93))
* **deps:** update dependency lucide-react to v1.79.0 ([#3955](https://github.com/MustardSeedNetworks/seed/issues/3955)) ([5c44bbb](https://github.com/MustardSeedNetworks/seed/commit/5c44bbb5b2a1cbf3a7f5660e1741d63f0593c83f))


### Miscellaneous

* **deps:** update dependency brace-expansion to v5.1.0 ([#3952](https://github.com/MustardSeedNetworks/seed/issues/3952)) ([3d949cd](https://github.com/MustardSeedNetworks/seed/commit/3d949cdf437ea01d736b5ba937bec6e8a2a4151c))

## [0.290.1](https://github.com/MustardSeedNetworks/seed/compare/v0.290.0...v0.290.1) (2026-11-30)


### Miscellaneous

* **deps:** lock file maintenance ([#3906](https://github.com/MustardSeedNetworks/seed/issues/3906)) ([2309c00](https://github.com/MustardSeedNetworks/seed/commit/2309c00fe6e9ddc2cb99d29ee145ecbc1ac6a153))

## [0.290.0](https://github.com/MustardSeedNetworks/seed/compare/v0.289.2...v0.290.0) (2026-11-30)


### Features

* **ui:** regroup the rail and Settings tabs (menu decision 2026-11-30) ([#3943](https://github.com/MustardSeedNetworks/seed/issues/3943)) ([c105bf8](https://github.com/MustardSeedNetworks/seed/commit/c105bf8a787a0d7eac4f2dad8e470f4224a0d9e3)), closes [#3942](https://github.com/MustardSeedNetworks/seed/issues/3942)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.78.0 ([#3944](https://github.com/MustardSeedNetworks/seed/issues/3944)) ([80e3394](https://github.com/MustardSeedNetworks/seed/commit/80e3394e9a4ab1b15a386a05e1212404d9e6254e))

## [0.289.2](https://github.com/MustardSeedNetworks/seed/compare/v0.289.1...v0.289.2) (2026-11-30)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.3 ([#3939](https://github.com/MustardSeedNetworks/seed/issues/3939)) ([31d3973](https://github.com/MustardSeedNetworks/seed/commit/31d397336f8323c1f6603a749a566b1b95a52bee))
* **deps:** update dependency @tanstack/react-virtual to v3.14.28 ([#3941](https://github.com/MustardSeedNetworks/seed/issues/3941)) ([5063a4d](https://github.com/MustardSeedNetworks/seed/commit/5063a4d6ebca036273d7c69e0f84410ada3248c1))

## [0.289.1](https://github.com/MustardSeedNetworks/seed/compare/v0.289.0...v0.289.1) (2026-11-29)


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.27 ([#3938](https://github.com/MustardSeedNetworks/seed/issues/3938)) ([60fbd34](https://github.com/MustardSeedNetworks/seed/commit/60fbd349f4e0dd3f28e86dadacbeda1ac2afd6b8))


### Miscellaneous

* **deps:** update dependency lint-staged to v17.6.2 ([#3936](https://github.com/MustardSeedNetworks/seed/issues/3936)) ([d832f95](https://github.com/MustardSeedNetworks/seed/commit/d832f953f3577df1191763dde2c06d3fd745ce83))

## [0.289.0](https://github.com/MustardSeedNetworks/seed/compare/v0.288.2...v0.289.0) (2026-11-29)


### Features

* **auth:** claim first run with the shared setup code ([#3933](https://github.com/MustardSeedNetworks/seed/issues/3933)) ([13e73f2](https://github.com/MustardSeedNetworks/seed/commit/13e73f23790746f9451ffa35dc4b7779ad36c0d9))
* **auth:** recover with the shared recovery token, revoke refresh on logout ([#3935](https://github.com/MustardSeedNetworks/seed/issues/3935)) ([fc75d4f](https://github.com/MustardSeedNetworks/seed/commit/fc75d4fc928e8b9e85fa4ea43087109dfaf8d0e5))

## [0.288.2](https://github.com/MustardSeedNetworks/seed/compare/v0.288.1...v0.288.2) (2026-11-29)


### Bug Fixes

* **auth:** one password policy for every path, SSO never bootstraps admin ([#3924](https://github.com/MustardSeedNetworks/seed/issues/3924)) ([fb67c31](https://github.com/MustardSeedNetworks/seed/commit/fb67c31a117d94f02d2193495297ce5a79f90e07))


### Code Refactoring

* **config:** remove auth.session_timeout ([#3929](https://github.com/MustardSeedNetworks/seed/issues/3929)) ([94b8b07](https://github.com/MustardSeedNetworks/seed/commit/94b8b071446a40c60f3f82f8de0d8198d3c556e9))

## [0.288.1](https://github.com/MustardSeedNetworks/seed/compare/v0.288.0...v0.288.1) (2026-11-28)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.2 ([#3927](https://github.com/MustardSeedNetworks/seed/issues/3927)) ([bce0f75](https://github.com/MustardSeedNetworks/seed/commit/bce0f75c122986a198b765281071f76f610765e5))


### Miscellaneous

* **deps:** update github actions ([#3925](https://github.com/MustardSeedNetworks/seed/issues/3925)) ([2e3b05b](https://github.com/MustardSeedNetworks/seed/commit/2e3b05b13165b618960419cbe0883a57e709b1aa))

## [0.288.0](https://github.com/MustardSeedNetworks/seed/compare/v0.287.0...v0.288.0) (2026-11-27)


### Features

* **ui:** adopt the shared rail status vocabulary and wide modal ([#3921](https://github.com/MustardSeedNetworks/seed/issues/3921)) ([3c0d76f](https://github.com/MustardSeedNetworks/seed/commit/3c0d76f704c9c8fc9dce94881722f556f78ad21f))

## [0.287.0](https://github.com/MustardSeedNetworks/seed/compare/v0.286.2...v0.287.0) (2026-11-27)


### Features

* **ui:** browse a polling target's MIB from its detail pane ([#3646](https://github.com/MustardSeedNetworks/seed/issues/3646)) ([d4f3732](https://github.com/MustardSeedNetworks/seed/commit/d4f373253e19cd0101a0ba204aa5906c61e542a3)), closes [#3546](https://github.com/MustardSeedNetworks/seed/issues/3546)


### Bug Fixes

* **ui:** do not request driver stats where the platform cannot serve them ([#3918](https://github.com/MustardSeedNetworks/seed/issues/3918)) ([3619bb0](https://github.com/MustardSeedNetworks/seed/commit/3619bb0e523f142015bef313092960d6664fd851)), closes [#3914](https://github.com/MustardSeedNetworks/seed/issues/3914)
* **ui:** size the command palette input to the shared target height ([#3917](https://github.com/MustardSeedNetworks/seed/issues/3917)) ([ec361bf](https://github.com/MustardSeedNetworks/seed/commit/ec361bf25aa1939d9ee727fe238fe9092474406a)), closes [#3915](https://github.com/MustardSeedNetworks/seed/issues/3915)


### Miscellaneous

* **deps:** update storybook monorepo to v10.6.8 ([#3912](https://github.com/MustardSeedNetworks/seed/issues/3912)) ([6ac82a1](https://github.com/MustardSeedNetworks/seed/commit/6ac82a157e9af02f20b17a019327ad3ef9ff2cd1))
* **ui:** remove modules and exports nothing references ([#3919](https://github.com/MustardSeedNetworks/seed/issues/3919)) ([08838ed](https://github.com/MustardSeedNetworks/seed/commit/08838edd1549ab4ed9512e87732e715ff8f0acba)), closes [#3916](https://github.com/MustardSeedNetworks/seed/issues/3916)

## [0.286.2](https://github.com/MustardSeedNetworks/seed/compare/v0.286.1...v0.286.2) (2026-11-27)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.77.0 ([#3910](https://github.com/MustardSeedNetworks/seed/issues/3910)) ([9d01d76](https://github.com/MustardSeedNetworks/seed/commit/9d01d76343d791447eb23d623458fb19c8435dd1))

## [0.286.1](https://github.com/MustardSeedNetworks/seed/compare/v0.286.0...v0.286.1) (2026-11-27)


### Miscellaneous

* **deps:** update markdownlint to v0.24.2 ([#3908](https://github.com/MustardSeedNetworks/seed/issues/3908)) ([89819c6](https://github.com/MustardSeedNetworks/seed/commit/89819c60113ee79f23fd989f61d0d25f53d32f61))

## [0.286.0](https://github.com/MustardSeedNetworks/seed/compare/v0.285.8...v0.286.0) (2026-11-27)


### Features

* **ui:** adopt the shared page components (UI-SEED-50) ([#3887](https://github.com/MustardSeedNetworks/seed/issues/3887)) ([b7691f0](https://github.com/MustardSeedNetworks/seed/commit/b7691f085ef9cb404a10262dbc0fd8d87381bdc8))


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.1 ([#3904](https://github.com/MustardSeedNetworks/seed/issues/3904)) ([1f0e73f](https://github.com/MustardSeedNetworks/seed/commit/1f0e73f19f405055fa644931b870cfa3299a1f8d))
* **deps:** update dependency tailwind-merge to v3.7.1 ([#3905](https://github.com/MustardSeedNetworks/seed/issues/3905)) ([a1ea84d](https://github.com/MustardSeedNetworks/seed/commit/a1ea84d8c9ae563574555598a55dc99c462e8a02))


### Miscellaneous

* **deps:** update goreleaser/goreleaser-cross docker tag to v1.27.3-4-v2.20.3 ([#3907](https://github.com/MustardSeedNetworks/seed/issues/3907)) ([f38c4f4](https://github.com/MustardSeedNetworks/seed/commit/f38c4f41d1512804cb10e4d13d0108c4efab95b9))

## [0.285.8](https://github.com/MustardSeedNetworks/seed/compare/v0.285.7...v0.285.8) (2026-11-26)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.76.0 ([#3900](https://github.com/MustardSeedNetworks/seed/issues/3900)) ([19b0f5d](https://github.com/MustardSeedNetworks/seed/commit/19b0f5da89694070d5099dd9f8d4ceb7beebf2be))

## [0.285.7](https://github.com/MustardSeedNetworks/seed/compare/v0.285.6...v0.285.7) (2026-11-26)


### Miscellaneous

* **deps:** update ossf/scorecard-action action to v2.6.0 ([#3898](https://github.com/MustardSeedNetworks/seed/issues/3898)) ([ff2272a](https://github.com/MustardSeedNetworks/seed/commit/ff2272aa6873216a90a88285e7f4014cf132fdb4))

## [0.285.6](https://github.com/MustardSeedNetworks/seed/compare/v0.285.5...v0.285.6) (2026-11-26)


### Miscellaneous

* **deps:** lock file maintenance ([#3896](https://github.com/MustardSeedNetworks/seed/issues/3896)) ([bdf731f](https://github.com/MustardSeedNetworks/seed/commit/bdf731f8add92531d6e58e774b6d2b4be531863b))

## [0.285.5](https://github.com/MustardSeedNetworks/seed/compare/v0.285.4...v0.285.5) (2026-11-26)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.0 ([#3892](https://github.com/MustardSeedNetworks/seed/issues/3892)) ([eea5f06](https://github.com/MustardSeedNetworks/seed/commit/eea5f06198913c9c62d3f1fd67c3144b955065e6))
* **deps:** update dependency lucide-react to v1.75.0 ([#3893](https://github.com/MustardSeedNetworks/seed/issues/3893)) ([2a9e345](https://github.com/MustardSeedNetworks/seed/commit/2a9e3453eea7dd35d963e42626ea74e46798e2ba))

## [0.285.4](https://github.com/MustardSeedNetworks/seed/compare/v0.285.3...v0.285.4) (2026-11-26)


### Bug Fixes

* **deps:** update dependency i18next-browser-languagedetector to v8.3.1 ([#3890](https://github.com/MustardSeedNetworks/seed/issues/3890)) ([931ce93](https://github.com/MustardSeedNetworks/seed/commit/931ce93597a951ff0965bc9b2895fb2db3a77613))


### Miscellaneous

* **deps:** update dependency msw to v3.0.7 ([#3888](https://github.com/MustardSeedNetworks/seed/issues/3888)) ([34b0a79](https://github.com/MustardSeedNetworks/seed/commit/34b0a7943c6ef6bd70e44eba2e1a8ab4306bd1d9))
* **deps:** update npm to v12.2.3 ([#3889](https://github.com/MustardSeedNetworks/seed/issues/3889)) ([2423ba5](https://github.com/MustardSeedNetworks/seed/commit/2423ba51960fb052bed488fd8e22352e97054d90))

## [0.285.3](https://github.com/MustardSeedNetworks/seed/compare/v0.285.2...v0.285.3) (2026-11-25)


### Miscellaneous

* **deps:** lock file maintenance ([#3881](https://github.com/MustardSeedNetworks/seed/issues/3881)) ([f11f5a8](https://github.com/MustardSeedNetworks/seed/commit/f11f5a82935676654ee7f247a0fe9dbf322ce80e))
* **deps:** update dependency @rolldown/plugin-babel to v0.3.1 ([#3805](https://github.com/MustardSeedNetworks/seed/issues/3805)) ([ad83bb3](https://github.com/MustardSeedNetworks/seed/commit/ad83bb36777c473db31911573fd3a488a0d4b49e))
* **deps:** update github actions ([#3884](https://github.com/MustardSeedNetworks/seed/issues/3884)) ([0860f39](https://github.com/MustardSeedNetworks/seed/commit/0860f39f3aecb9b3dea4943f3a0038f70e872c70))

## [0.285.2](https://github.com/MustardSeedNetworks/seed/compare/v0.285.1...v0.285.2) (2026-11-24)


### Miscellaneous

* **deps:** update dependency axe-core to v4.14.1 ([#3882](https://github.com/MustardSeedNetworks/seed/issues/3882)) ([b2d3727](https://github.com/MustardSeedNetworks/seed/commit/b2d3727b5ed27a9df7cb52cc827ca75958749e46))

## [0.285.1](https://github.com/MustardSeedNetworks/seed/compare/v0.285.0...v0.285.1) (2026-11-23)


### Miscellaneous

* **deps:** lock file maintenance ([#3880](https://github.com/MustardSeedNetworks/seed/issues/3880)) ([4b8e291](https://github.com/MustardSeedNetworks/seed/commit/4b8e291d557fdec788c41a9b892dea40a95565b8))
* **deps:** update dependency lint-staged to v17.6.1 ([#3878](https://github.com/MustardSeedNetworks/seed/issues/3878)) ([b038137](https://github.com/MustardSeedNetworks/seed/commit/b038137b5fa92b45b86ef1e8b3a8ec61c5202bbb))

## [0.285.0](https://github.com/MustardSeedNetworks/seed/compare/v0.284.3...v0.285.0) (2026-11-22)


### Features

* **release:** sign and notarize the macos pkg and ship the wi-fi helper ([#3875](https://github.com/MustardSeedNetworks/seed/issues/3875)) ([d11bd53](https://github.com/MustardSeedNetworks/seed/commit/d11bd531f355dac36c870b61b5819a18f89b068e))


### Continuous Integration

* run race and browser e2e in the merge queue only ([#3876](https://github.com/MustardSeedNetworks/seed/issues/3876)) ([3436d18](https://github.com/MustardSeedNetworks/seed/commit/3436d1823c4dd7609046cb3dd0b812268d91dfa7)), closes [#3874](https://github.com/MustardSeedNetworks/seed/issues/3874)


### Miscellaneous

* **deps:** lock file maintenance ([#3872](https://github.com/MustardSeedNetworks/seed/issues/3872)) ([f839947](https://github.com/MustardSeedNetworks/seed/commit/f839947d05eb456fc4a35f1c6fe70d5925fdb3c4))

## [0.284.3](https://github.com/MustardSeedNetworks/seed/compare/v0.284.2...v0.284.3) (2026-11-22)


### Bug Fixes

* **windows:** adopt foundation securedir for the service data dir ([#3869](https://github.com/MustardSeedNetworks/seed/issues/3869)) ([e7ce398](https://github.com/MustardSeedNetworks/seed/commit/e7ce3982f99479f4ce629554dd2a4ffde7ba6cff))


### Miscellaneous

* **deps:** update dependency msw to v3.0.6 ([#3867](https://github.com/MustardSeedNetworks/seed/issues/3867)) ([688df33](https://github.com/MustardSeedNetworks/seed/commit/688df33a3a7095ebbc98071541a26abea843df20))

## [0.284.2](https://github.com/MustardSeedNetworks/seed/compare/v0.284.1...v0.284.2) (2026-11-22)


### Bug Fixes

* **windows:** keep service data under programdata and lock it down ([#3852](https://github.com/MustardSeedNetworks/seed/issues/3852)) ([7967ccb](https://github.com/MustardSeedNetworks/seed/commit/7967ccb03eb68cfeb3548094354e4d83236b7d25))
* **windows:** point console commands at the service config ([#3866](https://github.com/MustardSeedNetworks/seed/issues/3866)) ([3fc3ad1](https://github.com/MustardSeedNetworks/seed/commit/3fc3ad154e21c27ef21f474a36e70e3791c3da44))

## [0.284.1](https://github.com/MustardSeedNetworks/seed/compare/v0.284.0...v0.284.1) (2026-11-22)


### Miscellaneous

* **deps:** lock file maintenance ([#3862](https://github.com/MustardSeedNetworks/seed/issues/3862)) ([e55bbf9](https://github.com/MustardSeedNetworks/seed/commit/e55bbf9a550abf6c519a601c91aa561f4e1826ce))
* **deps:** lock file maintenance ([#3864](https://github.com/MustardSeedNetworks/seed/issues/3864)) ([ebc856a](https://github.com/MustardSeedNetworks/seed/commit/ebc856a1fc32f643a8bb3a0da95110c1761f8f1e))

## [0.284.0](https://github.com/MustardSeedNetworks/seed/compare/v0.283.0...v0.284.0) (2026-11-21)


### Features

* **cli:** add status, logs, support-bundle, backup and restore ([#3846](https://github.com/MustardSeedNetworks/seed/issues/3846)) ([0c060fe](https://github.com/MustardSeedNetworks/seed/commit/0c060fec2fb850dc3874af0d6c25aa813d05cfbc)), closes [#3845](https://github.com/MustardSeedNetworks/seed/issues/3845)


### Bug Fixes

* **deps:** update dependency i18next to v26.7.2 ([#3810](https://github.com/MustardSeedNetworks/seed/issues/3810)) ([457adda](https://github.com/MustardSeedNetworks/seed/commit/457adda507c7580326b779d7e18c6818fdaa808e))
* **deps:** update dependency i18next-browser-languagedetector to v8.3.0 ([#3811](https://github.com/MustardSeedNetworks/seed/issues/3811)) ([d48f946](https://github.com/MustardSeedNetworks/seed/commit/d48f946e87f1738352a8e0ac59eeab422cfa596b))
* **deps:** update dependency react-hook-form to v7.92.0 ([#3856](https://github.com/MustardSeedNetworks/seed/issues/3856)) ([5ecf048](https://github.com/MustardSeedNetworks/seed/commit/5ecf0487630eb0bfab0eebb45b9f0d82fb234fa3))
* **deps:** update dependency react-i18next to v17.1.13 ([#3851](https://github.com/MustardSeedNetworks/seed/issues/3851)) ([3b89f6b](https://github.com/MustardSeedNetworks/seed/commit/3b89f6b237a8b17623242a380451e6be6408174f))
* **deps:** update dependency zustand to v5.1.0 ([#3858](https://github.com/MustardSeedNetworks/seed/issues/3858)) ([eecdf4d](https://github.com/MustardSeedNetworks/seed/commit/eecdf4d84291fe7a75af85bf5582fa8ec2baca93))


### Miscellaneous

* **deps:** update dependency @vitejs/plugin-react to v6.3.0 ([#3854](https://github.com/MustardSeedNetworks/seed/issues/3854)) ([420e5c9](https://github.com/MustardSeedNetworks/seed/commit/420e5c9bc0eb2e27c7644d2f3ee0a9e76dcb2f30))

## [0.283.0](https://github.com/MustardSeedNetworks/seed/compare/v0.282.51...v0.283.0) (2026-11-21)


### Features

* **release:** ship a macos pkg from ci ([#3844](https://github.com/MustardSeedNetworks/seed/issues/3844)) ([5992060](https://github.com/MustardSeedNetworks/seed/commit/59920606889ff0af7e87521a14f242b4e5340371)), closes [#3842](https://github.com/MustardSeedNetworks/seed/issues/3842)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.107.1 ([#3815](https://github.com/MustardSeedNetworks/seed/issues/3815)) ([8346aa7](https://github.com/MustardSeedNetworks/seed/commit/8346aa7c151681322393709ea97b061dbc8e2b1c))
* **deps:** update dependency immer to v11.2.10 ([#3850](https://github.com/MustardSeedNetworks/seed/issues/3850)) ([e3670a6](https://github.com/MustardSeedNetworks/seed/commit/e3670a6185c53c69607bdf293b518aca43f1c177))
* **ui:** bring seed web UI to fleet parity ([#3824](https://github.com/MustardSeedNetworks/seed/issues/3824)) ([f3e2d11](https://github.com/MustardSeedNetworks/seed/commit/f3e2d110e1059fa755fa5edeca307b068e863fa3)), closes [#3821](https://github.com/MustardSeedNetworks/seed/issues/3821)

## [0.282.51](https://github.com/MustardSeedNetworks/seed/compare/v0.282.50...v0.282.51) (2026-11-21)


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.26 ([#3841](https://github.com/MustardSeedNetworks/seed/issues/3841)) ([5f428af](https://github.com/MustardSeedNetworks/seed/commit/5f428af40072d5e258e0df333be74a423545ee00))


### Miscellaneous

* **deps:** lock file maintenance ([#3813](https://github.com/MustardSeedNetworks/seed/issues/3813)) ([c3eb7af](https://github.com/MustardSeedNetworks/seed/commit/c3eb7af83631bf2e356e091b0cb436febf75f454))

## [0.282.50](https://github.com/MustardSeedNetworks/seed/compare/v0.282.49...v0.282.50) (2026-11-21)


### Bug Fixes

* **deps:** update dependency @tailwindcss/postcss to v4.3.5 ([#3839](https://github.com/MustardSeedNetworks/seed/issues/3839)) ([9f2f08f](https://github.com/MustardSeedNetworks/seed/commit/9f2f08fa0a8d6be80f5be70ee82d4a52db2bb296))
* **release:** ship the real windows installer and correct docs versions ([#3823](https://github.com/MustardSeedNetworks/seed/issues/3823)) ([4bec614](https://github.com/MustardSeedNetworks/seed/commit/4bec614cb6e309b4b37bc81c797efd6527504259))

## [0.282.49](https://github.com/MustardSeedNetworks/seed/compare/v0.282.48...v0.282.49) (2026-11-21)


### Miscellaneous

* **deps:** update node toolchain ([#3836](https://github.com/MustardSeedNetworks/seed/issues/3836)) ([7141a3f](https://github.com/MustardSeedNetworks/seed/commit/7141a3f55c3c719f67fa46bc52493e60c451f082))
* **deps:** update storybook monorepo to v10.6.7 ([#3838](https://github.com/MustardSeedNetworks/seed/issues/3838)) ([4b1e4d4](https://github.com/MustardSeedNetworks/seed/commit/4b1e4d4782b00053837a127bf943652fea776756))

## [0.282.48](https://github.com/MustardSeedNetworks/seed/compare/v0.282.47...v0.282.48) (2026-11-21)


### Miscellaneous

* **deps:** update github actions ([#3833](https://github.com/MustardSeedNetworks/seed/issues/3833)) ([60562e0](https://github.com/MustardSeedNetworks/seed/commit/60562e0e22f54cb8c3f82a9687866e9362cb8b3f))
* **deps:** update markdownlint to v0.24.1 ([#3835](https://github.com/MustardSeedNetworks/seed/issues/3835)) ([bd8e886](https://github.com/MustardSeedNetworks/seed/commit/bd8e8868876c129ba713344fc7b53e66590d97c0))

## [0.282.47](https://github.com/MustardSeedNetworks/seed/compare/v0.282.46...v0.282.47) (2026-11-21)


### Miscellaneous

* **deps:** update dependency postcss to v8.5.33 ([#3830](https://github.com/MustardSeedNetworks/seed/issues/3830)) ([3713ef5](https://github.com/MustardSeedNetworks/seed/commit/3713ef52138ddf9c756955f846b0e7f77acc6cfa))
* **deps:** update dependency rollup-plugin-visualizer to v7.1.3 ([#3832](https://github.com/MustardSeedNetworks/seed/issues/3832)) ([dd3713d](https://github.com/MustardSeedNetworks/seed/commit/dd3713d9ca07022e010c732d2b38e1ddd571cebb))

## [0.282.46](https://github.com/MustardSeedNetworks/seed/compare/v0.282.45...v0.282.46) (2026-11-21)


### Miscellaneous

* **deps:** update dependency brace-expansion to v5.0.13 ([#3827](https://github.com/MustardSeedNetworks/seed/issues/3827)) ([dd37401](https://github.com/MustardSeedNetworks/seed/commit/dd37401e918c0cc15a86fe31f1c544486b054363))
* **deps:** update dependency msw to v3.0.5 ([#3829](https://github.com/MustardSeedNetworks/seed/issues/3829)) ([5b94b14](https://github.com/MustardSeedNetworks/seed/commit/5b94b14a7b7f4c393bc8e8220182bd4c800a7b6a))

## [0.282.45](https://github.com/MustardSeedNetworks/seed/compare/v0.282.44...v0.282.45) (2026-11-21)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.73.0 ([#3812](https://github.com/MustardSeedNetworks/seed/issues/3812)) ([96fdfc2](https://github.com/MustardSeedNetworks/seed/commit/96fdfc2cba6f01fd2467d9ed4dd2554d94396868))


### Miscellaneous

* **deps:** update dependency @babel/core to v7.29.13 ([#3826](https://github.com/MustardSeedNetworks/seed/issues/3826)) ([bd9dde9](https://github.com/MustardSeedNetworks/seed/commit/bd9dde924c4b53e6873ca4704afeaa6d3d12b144))

## [0.282.44](https://github.com/MustardSeedNetworks/seed/compare/v0.282.43...v0.282.44) (2026-11-20)


### Bug Fixes

* **deps:** move to Go 1.27.4 and x/net v0.62.0 for GO-2026-6859 ([#3817](https://github.com/MustardSeedNetworks/seed/issues/3817)) ([ae0d44c](https://github.com/MustardSeedNetworks/seed/commit/ae0d44c035adb12604fa3fe81044c8011b336a2f)), closes [#3816](https://github.com/MustardSeedNetworks/seed/issues/3816)
* **deps:** update module golang.org/x/crypto to v0.59.0 [security] ([#3818](https://github.com/MustardSeedNetworks/seed/issues/3818)) ([7364354](https://github.com/MustardSeedNetworks/seed/commit/736435468ded972c4f101b342e0171d4525970d2))

## [0.282.43](https://github.com/MustardSeedNetworks/seed/compare/v0.282.42...v0.282.43) (2026-11-06)


### Miscellaneous

* **deps:** lock file maintenance ([#3808](https://github.com/MustardSeedNetworks/seed/issues/3808)) ([91a3213](https://github.com/MustardSeedNetworks/seed/commit/91a321324df754cd2319cf6e9adaab6c2a2bf641))

## [0.282.42](https://github.com/MustardSeedNetworks/seed/compare/v0.282.41...v0.282.42) (2026-11-05)


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.24 ([#3804](https://github.com/MustardSeedNetworks/seed/issues/3804)) ([832d7b6](https://github.com/MustardSeedNetworks/seed/commit/832d7b61439e97dc720019cfe8d610f2122798c3))


### Miscellaneous

* **deps:** lock file maintenance ([#3806](https://github.com/MustardSeedNetworks/seed/issues/3806)) ([1203aac](https://github.com/MustardSeedNetworks/seed/commit/1203aacb88b3fe42c5bf0e15fa0e710dc5dce24e))

## [0.282.41](https://github.com/MustardSeedNetworks/seed/compare/v0.282.40...v0.282.41) (2026-11-05)


### Miscellaneous

* **deps:** update node.js to v26.13.0 ([#3792](https://github.com/MustardSeedNetworks/seed/issues/3792)) ([593bb1b](https://github.com/MustardSeedNetworks/seed/commit/593bb1b10d27e7ad948e231fa469cfbdf93cb151))

## [0.282.40](https://github.com/MustardSeedNetworks/seed/compare/v0.282.39...v0.282.40) (2026-11-05)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.64.0 ([#3800](https://github.com/MustardSeedNetworks/seed/issues/3800)) ([5a2c932](https://github.com/MustardSeedNetworks/seed/commit/5a2c9329490182db2a59a8167852941e182982e6))


### Miscellaneous

* **deps:** lock file maintenance ([#3802](https://github.com/MustardSeedNetworks/seed/issues/3802)) ([bf516ab](https://github.com/MustardSeedNetworks/seed/commit/bf516abe2d5e42ddf4992be770a88ac5f8665e62))

## [0.282.39](https://github.com/MustardSeedNetworks/seed/compare/v0.282.38...v0.282.39) (2026-11-05)


### Miscellaneous

* **deps:** lock file maintenance ([#3797](https://github.com/MustardSeedNetworks/seed/issues/3797)) ([70ddade](https://github.com/MustardSeedNetworks/seed/commit/70ddade1b8adebdad6b3bda9a3dbf78cfe853b42))
* **deps:** lock file maintenance ([#3799](https://github.com/MustardSeedNetworks/seed/issues/3799)) ([afeca1d](https://github.com/MustardSeedNetworks/seed/commit/afeca1d09a789c219a59705f9261e2588f6f3e2e))

## [0.282.38](https://github.com/MustardSeedNetworks/seed/compare/v0.282.37...v0.282.38) (2026-11-04)


### Bug Fixes

* **deps:** update dependency @hookform/resolvers to v6.0.2 ([#3795](https://github.com/MustardSeedNetworks/seed/issues/3795)) ([6de62d0](https://github.com/MustardSeedNetworks/seed/commit/6de62d0db06edc8eb60bce2777eee9ef5696dae2))

## [0.282.37](https://github.com/MustardSeedNetworks/seed/compare/v0.282.36...v0.282.37) (2026-11-04)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.63.0 ([#3794](https://github.com/MustardSeedNetworks/seed/issues/3794)) ([b95f174](https://github.com/MustardSeedNetworks/seed/commit/b95f174799e3399211ace51f62737b5ee6866e12))


### Miscellaneous

* **deps:** lock file maintenance ([#3791](https://github.com/MustardSeedNetworks/seed/issues/3791)) ([9f8085a](https://github.com/MustardSeedNetworks/seed/commit/9f8085a75853f835c03f3cade1f8ddbac7df3394))

## [0.282.36](https://github.com/MustardSeedNetworks/seed/compare/v0.282.35...v0.282.36) (2026-11-04)


### Miscellaneous

* **deps:** lock file maintenance ([#3787](https://github.com/MustardSeedNetworks/seed/issues/3787)) ([760a938](https://github.com/MustardSeedNetworks/seed/commit/760a938ae95cc059945d9e73d7ff4c4fe2fbc9f9))
* **deps:** update storybook monorepo to v10.6.5 ([#3790](https://github.com/MustardSeedNetworks/seed/issues/3790)) ([4bca852](https://github.com/MustardSeedNetworks/seed/commit/4bca85231151c5b80639f6aa7f2ac69ac5db8ac2))

## [0.282.35](https://github.com/MustardSeedNetworks/seed/compare/v0.282.34...v0.282.35) (2026-11-03)


### Bug Fixes

* **deps:** update dependency @hookform/resolvers to v6.0.1 ([#3785](https://github.com/MustardSeedNetworks/seed/issues/3785)) ([742cc53](https://github.com/MustardSeedNetworks/seed/commit/742cc535a3b3119648e48e79ffe2ae0fdacd8b3f))
* **deps:** update dependency lucide-react to v1.62.0 ([#3786](https://github.com/MustardSeedNetworks/seed/issues/3786)) ([4240ed0](https://github.com/MustardSeedNetworks/seed/commit/4240ed0b8c5bf0d5f462d85dffbdd8cff247099c))

## [0.282.34](https://github.com/MustardSeedNetworks/seed/compare/v0.282.33...v0.282.34) (2026-11-03)


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.23 ([#3778](https://github.com/MustardSeedNetworks/seed/issues/3778)) ([4034f46](https://github.com/MustardSeedNetworks/seed/commit/4034f46b6643b71b0ee15bc404f03670529658bc))


### Miscellaneous

* **deps:** lock file maintenance ([#3783](https://github.com/MustardSeedNetworks/seed/issues/3783)) ([239ca6a](https://github.com/MustardSeedNetworks/seed/commit/239ca6ae7d1920e0bb41a3dd805999798a0bfd07))

## [0.282.33](https://github.com/MustardSeedNetworks/seed/compare/v0.282.32...v0.282.33) (2026-11-03)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.105.0 ([#3779](https://github.com/MustardSeedNetworks/seed/issues/3779)) ([0b10955](https://github.com/MustardSeedNetworks/seed/commit/0b109550210dd1dd9bbc772eaac44bb4c47c9b44))


### Miscellaneous

* **deps:** lock file maintenance ([#3780](https://github.com/MustardSeedNetworks/seed/issues/3780)) ([69f9a8c](https://github.com/MustardSeedNetworks/seed/commit/69f9a8c852297ea6e3a36ca248ff5bb11bf761ee))

## [0.282.32](https://github.com/MustardSeedNetworks/seed/compare/v0.282.31...v0.282.32) (2026-11-03)


### Miscellaneous

* **deps:** update dependency postcss to v8.5.32 ([#3776](https://github.com/MustardSeedNetworks/seed/issues/3776)) ([f916ed5](https://github.com/MustardSeedNetworks/seed/commit/f916ed57cc2caf1a237256c26d41a32c1fd0ea5e))
* **deps:** update storybook monorepo to v10.6.4 ([#3777](https://github.com/MustardSeedNetworks/seed/issues/3777)) ([0a0eae7](https://github.com/MustardSeedNetworks/seed/commit/0a0eae7140ac8052c7661b96dde43e72075c7e1c))

## [0.282.31](https://github.com/MustardSeedNetworks/seed/compare/v0.282.30...v0.282.31) (2026-11-02)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.11 ([#3771](https://github.com/MustardSeedNetworks/seed/issues/3771)) ([ab63ea7](https://github.com/MustardSeedNetworks/seed/commit/ab63ea711444d238c1e9fcb6adcbff6aaa9ea2ab))


### Miscellaneous

* **deps:** lock file maintenance ([#3775](https://github.com/MustardSeedNetworks/seed/issues/3775)) ([fe4b126](https://github.com/MustardSeedNetworks/seed/commit/fe4b1264f0b2303db56bfa9c45ff68a1c4cd2387))

## [0.282.30](https://github.com/MustardSeedNetworks/seed/compare/v0.282.29...v0.282.30) (2026-11-01)


### Bug Fixes

* **deps:** update dependency i18next-browser-languagedetector to v8.2.3 ([#3772](https://github.com/MustardSeedNetworks/seed/issues/3772)) ([fcc123f](https://github.com/MustardSeedNetworks/seed/commit/fcc123f0f5ad9321ab268d794f6ae1077601afe7))
* **deps:** update dependency react-i18next to v17.1.9 ([#3769](https://github.com/MustardSeedNetworks/seed/issues/3769)) ([9b89a52](https://github.com/MustardSeedNetworks/seed/commit/9b89a5257ba38cbbee127f98429d92b9be8b52c3))


### Miscellaneous

* **deps:** lock file maintenance ([#3767](https://github.com/MustardSeedNetworks/seed/issues/3767)) ([40bcf76](https://github.com/MustardSeedNetworks/seed/commit/40bcf76c48ee28e033da442008a4109c3e64ca23))
* **deps:** lock file maintenance ([#3770](https://github.com/MustardSeedNetworks/seed/issues/3770)) ([d9223bc](https://github.com/MustardSeedNetworks/seed/commit/d9223bce9f06403a9189ce217b9c53f9b449097b))

## [0.282.29](https://github.com/MustardSeedNetworks/seed/compare/v0.282.28...v0.282.29) (2026-11-01)


### Miscellaneous

* **deps:** lock file maintenance ([#3765](https://github.com/MustardSeedNetworks/seed/issues/3765)) ([ab4bdb5](https://github.com/MustardSeedNetworks/seed/commit/ab4bdb517a1870f2526cde0cad1211a6fed4c10c))

## [0.282.28](https://github.com/MustardSeedNetworks/seed/compare/v0.282.27...v0.282.28) (2026-10-31)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.1.8 ([#3762](https://github.com/MustardSeedNetworks/seed/issues/3762)) ([1358a98](https://github.com/MustardSeedNetworks/seed/commit/1358a986033dd192af1c1e546f1ad77f51338bd0))


### Miscellaneous

* **deps:** lock file maintenance ([#3763](https://github.com/MustardSeedNetworks/seed/issues/3763)) ([2791024](https://github.com/MustardSeedNetworks/seed/commit/2791024ea39a692bc113e16e3f7df672a6355900))

## [0.282.27](https://github.com/MustardSeedNetworks/seed/compare/v0.282.26...v0.282.27) (2026-10-31)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.10 ([#3760](https://github.com/MustardSeedNetworks/seed/issues/3760)) ([e259b9b](https://github.com/MustardSeedNetworks/seed/commit/e259b9b507a613c18a9d3d77c511228422a72bfe))
* **deps:** update dependency i18next to v26.5.9 ([#3757](https://github.com/MustardSeedNetworks/seed/issues/3757)) ([bb0e051](https://github.com/MustardSeedNetworks/seed/commit/bb0e0511b689ef7491f21df9c9449b4783b8caf5))
* **deps:** update dependency react-i18next to v17.1.7 ([#3758](https://github.com/MustardSeedNetworks/seed/issues/3758)) ([ac918b6](https://github.com/MustardSeedNetworks/seed/commit/ac918b6de0c24aca160d1422260b9e59070e5e52))


### Miscellaneous

* **deps:** lock file maintenance ([#3761](https://github.com/MustardSeedNetworks/seed/issues/3761)) ([47daffb](https://github.com/MustardSeedNetworks/seed/commit/47daffb1e9ba16a4631cb09d50d00a4fce20d7b9))

## [0.282.26](https://github.com/MustardSeedNetworks/seed/compare/v0.282.25...v0.282.26) (2026-10-31)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.7 ([#3748](https://github.com/MustardSeedNetworks/seed/issues/3748)) ([aa35fd3](https://github.com/MustardSeedNetworks/seed/commit/aa35fd3251e4e990e312c5bb89825a1bbbfeed57))
* **deps:** update dependency i18next to v26.5.8 ([#3754](https://github.com/MustardSeedNetworks/seed/issues/3754)) ([1a5d2f8](https://github.com/MustardSeedNetworks/seed/commit/1a5d2f89e8bd6570aab09a970b24729c8612b2d7))
* **deps:** update dependency i18next-browser-languagedetector to v8.2.2 ([#3749](https://github.com/MustardSeedNetworks/seed/issues/3749)) ([70b1ac5](https://github.com/MustardSeedNetworks/seed/commit/70b1ac510af28b0a65afa30e31696f214cf0f845))
* **deps:** update dependency react-hook-form to v7.91.0 ([#3751](https://github.com/MustardSeedNetworks/seed/issues/3751)) ([f2cf236](https://github.com/MustardSeedNetworks/seed/commit/f2cf23621f916650279ef7d4a447e65977ee4660))
* **deps:** update dependency react-i18next to v17.1.5 ([#3750](https://github.com/MustardSeedNetworks/seed/issues/3750)) ([1870094](https://github.com/MustardSeedNetworks/seed/commit/1870094c6f3643e554aa42d06b95ce4da99ad410))
* **deps:** update dependency react-i18next to v17.1.6 ([#3755](https://github.com/MustardSeedNetworks/seed/issues/3755)) ([b876b84](https://github.com/MustardSeedNetworks/seed/commit/b876b841d6ee62a756fc8e944a4690b47892a63e))


### Miscellaneous

* **deps:** lock file maintenance ([#3752](https://github.com/MustardSeedNetworks/seed/issues/3752)) ([9dfb62f](https://github.com/MustardSeedNetworks/seed/commit/9dfb62f8bee1a11130ad3d678bdf28687d5cf6ae))
* **deps:** lock file maintenance ([#3756](https://github.com/MustardSeedNetworks/seed/issues/3756)) ([7e0cb63](https://github.com/MustardSeedNetworks/seed/commit/7e0cb63a364e65ecd174b1dcf06329451c0270c0))

## [0.282.25](https://github.com/MustardSeedNetworks/seed/compare/v0.282.24...v0.282.25) (2026-10-30)


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.22 ([#3739](https://github.com/MustardSeedNetworks/seed/issues/3739)) ([a7e0c47](https://github.com/MustardSeedNetworks/seed/commit/a7e0c4720933e7cd5f4594fbb7f8ae6dc4869e87))
* **deps:** update dependency i18next to v26.5.6 ([#3740](https://github.com/MustardSeedNetworks/seed/issues/3740)) ([cb20fc8](https://github.com/MustardSeedNetworks/seed/commit/cb20fc809d6a46061a9374e9952a28407a302d3f))
* **deps:** update dependency immer to v11.2.9 ([#3741](https://github.com/MustardSeedNetworks/seed/issues/3741)) ([27ad9e8](https://github.com/MustardSeedNetworks/seed/commit/27ad9e802984e7f2e1b285938dbb06ba6339be46))


### Miscellaneous

* **deps:** update securego/gosec action to v2.30.0 ([#3747](https://github.com/MustardSeedNetworks/seed/issues/3747)) ([10bdbb6](https://github.com/MustardSeedNetworks/seed/commit/10bdbb60ee545b00b618be37950e057e277ae7b5))

## [0.282.24](https://github.com/MustardSeedNetworks/seed/compare/v0.282.23...v0.282.24) (2026-10-29)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.1.3 ([#3742](https://github.com/MustardSeedNetworks/seed/issues/3742)) ([075c17c](https://github.com/MustardSeedNetworks/seed/commit/075c17ccc24c5d9d1e44e645663e76c31b4af99f))


### Miscellaneous

* **deps:** lock file maintenance ([#3744](https://github.com/MustardSeedNetworks/seed/issues/3744)) ([f76485c](https://github.com/MustardSeedNetworks/seed/commit/f76485c95ad80b2d48cbcd90b567a5eb9fec3945))

## [0.282.23](https://github.com/MustardSeedNetworks/seed/compare/v0.282.22...v0.282.23) (2026-10-29)


### Bug Fixes

* **deps:** update dependency zustand to v5.0.16 ([#3737](https://github.com/MustardSeedNetworks/seed/issues/3737)) ([e2aa11b](https://github.com/MustardSeedNetworks/seed/commit/e2aa11b979d381b14424721394f6923c7afbcb57))

## [0.282.22](https://github.com/MustardSeedNetworks/seed/compare/v0.282.21...v0.282.22) (2026-10-29)


### Bug Fixes

* **deps:** update dependency immer to v11.2.7 ([#3732](https://github.com/MustardSeedNetworks/seed/issues/3732)) ([93e2bf3](https://github.com/MustardSeedNetworks/seed/commit/93e2bf3906d9ca6414c2ebb6a270c0e4e0d6bf3d))
* **deps:** update go dependencies ([#3733](https://github.com/MustardSeedNetworks/seed/issues/3733)) ([ceae164](https://github.com/MustardSeedNetworks/seed/commit/ceae164c495439ab9984c98d3bd06cd2084b6609))


### Miscellaneous

* **deps:** lock file maintenance ([#3735](https://github.com/MustardSeedNetworks/seed/issues/3735)) ([1117a0e](https://github.com/MustardSeedNetworks/seed/commit/1117a0ef5372b827346fb4209d308cddea68d547))
* **deps:** update github/codeql-action action to v4.39.1 ([#3731](https://github.com/MustardSeedNetworks/seed/issues/3731)) ([1ecaa9d](https://github.com/MustardSeedNetworks/seed/commit/1ecaa9d9193880526aac1576aeb3132beb272c03))

## [0.282.21](https://github.com/MustardSeedNetworks/seed/compare/v0.282.20...v0.282.21) (2026-10-28)


### Bug Fixes

* **tftp:** close the session socket on stop so Serve cannot hang ([#3729](https://github.com/MustardSeedNetworks/seed/issues/3729)) ([46b3daa](https://github.com/MustardSeedNetworks/seed/commit/46b3daa5185999e1dc4f5af8795589210d8beaa4)), closes [#3456](https://github.com/MustardSeedNetworks/seed/issues/3456)


### Miscellaneous

* **deps:** update dependency @chromatic-com/storybook to v5.6.0 ([#3718](https://github.com/MustardSeedNetworks/seed/issues/3718)) ([6405e98](https://github.com/MustardSeedNetworks/seed/commit/6405e983a2fa068f8b8f82a9ee5f68bc66c4745e))

## [0.282.20](https://github.com/MustardSeedNetworks/seed/compare/v0.282.19...v0.282.20) (2026-10-28)


### Bug Fixes

* **deps:** update dependency @hookform/resolvers to v6 ([#3701](https://github.com/MustardSeedNetworks/seed/issues/3701)) ([54fd7e9](https://github.com/MustardSeedNetworks/seed/commit/54fd7e98a99487746c93fa5be508ea9d0a35c9c2))


### Miscellaneous

* **deps:** lock file maintenance ([#3710](https://github.com/MustardSeedNetworks/seed/issues/3710)) ([2853e2a](https://github.com/MustardSeedNetworks/seed/commit/2853e2aa88d6bf0186da4c705c02abdadbf4235a))

## [0.282.19](https://github.com/MustardSeedNetworks/seed/compare/v0.282.18...v0.282.19) (2026-10-28)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.4 ([#3727](https://github.com/MustardSeedNetworks/seed/issues/3727)) ([039bf24](https://github.com/MustardSeedNetworks/seed/commit/039bf245a6fb42972a80a074908e71917ee8e65d))
* **deps:** update dependency immer to v11.2.6 ([#3722](https://github.com/MustardSeedNetworks/seed/issues/3722)) ([87dd11f](https://github.com/MustardSeedNetworks/seed/commit/87dd11f7ddce088c5b1a3dcf22725715757f9f69))
* **deps:** update dependency lucide-react to v1.61.0 ([#3724](https://github.com/MustardSeedNetworks/seed/issues/3724)) ([2ecc65b](https://github.com/MustardSeedNetworks/seed/commit/2ecc65b21010d33cce86b32a43d87cec3ca62100))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.13.9 ([#3702](https://github.com/MustardSeedNetworks/seed/issues/3702)) ([74ac9cb](https://github.com/MustardSeedNetworks/seed/commit/74ac9cb6f6d29a3c4c6d20852a138149a60cfb80))


### Miscellaneous

* **deps:** update dependency markdownlint-cli2 to v0.24.0 ([#3726](https://github.com/MustardSeedNetworks/seed/issues/3726)) ([42aab08](https://github.com/MustardSeedNetworks/seed/commit/42aab081fff1ab848885aa9bbb9fa56239375c32))
* **deps:** update dependency vite to v8.3.5 ([#3721](https://github.com/MustardSeedNetworks/seed/issues/3721)) ([b0c336a](https://github.com/MustardSeedNetworks/seed/commit/b0c336ad628bd162b205c07f1630195d6b38447c))
* **deps:** update pre-commit hook davidanson/markdownlint-cli2 to v0.24.0 ([#3723](https://github.com/MustardSeedNetworks/seed/issues/3723)) ([a891cf6](https://github.com/MustardSeedNetworks/seed/commit/a891cf6835086669f321e7988632f4e5b0be0e25))

## [0.282.18](https://github.com/MustardSeedNetworks/seed/compare/v0.282.17...v0.282.18) (2026-10-28)


### Bug Fixes

* **deps:** update dependency immer to v11.2.3 ([#3719](https://github.com/MustardSeedNetworks/seed/issues/3719)) ([937c47d](https://github.com/MustardSeedNetworks/seed/commit/937c47dfa5e5c07b72a0f56aa6fe244fe72bd213))


### Miscellaneous

* **deps:** bump golangci-lint to v2.15.0 ([#3715](https://github.com/MustardSeedNetworks/seed/issues/3715)) ([18c2763](https://github.com/MustardSeedNetworks/seed/commit/18c2763344fb9a46324b080237d542f9e9644dca)), closes [#3714](https://github.com/MustardSeedNetworks/seed/issues/3714)
* **deps:** update node.js to v26.12.1 ([#3720](https://github.com/MustardSeedNetworks/seed/issues/3720)) ([a3f9bbc](https://github.com/MustardSeedNetworks/seed/commit/a3f9bbc22adcc11660a0f42ea1e27ddc83da38a6))
* **deps:** update storybook monorepo to v10.6.3 ([#3717](https://github.com/MustardSeedNetworks/seed/issues/3717)) ([2fc851e](https://github.com/MustardSeedNetworks/seed/commit/2fc851e5c4bc6ac72b5f8f30fab1dc2e23787ad0))

## [0.282.17](https://github.com/MustardSeedNetworks/seed/compare/v0.282.16...v0.282.17) (2026-10-27)


### Bug Fixes

* **deps:** update frontend toolchain ([#3651](https://github.com/MustardSeedNetworks/seed/issues/3651)) ([a88f21e](https://github.com/MustardSeedNetworks/seed/commit/a88f21eee285fb9465315392834493abe3ca93f9))


### Continuous Integration

* drop push-time scans and reconcile releases daily ([#3603](https://github.com/MustardSeedNetworks/seed/issues/3603)) ([b9308f4](https://github.com/MustardSeedNetworks/seed/commit/b9308f443f143b97f01370e3cfc8e399bd8a41d3))

## [0.282.16](https://github.com/MustardSeedNetworks/seed/compare/v0.282.15...v0.282.16) (2026-10-27)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.60.0 ([#3709](https://github.com/MustardSeedNetworks/seed/issues/3709)) ([52607c0](https://github.com/MustardSeedNetworks/seed/commit/52607c0f4074073f34cb5459a3b0a6e363da3d3e))

## [0.282.15](https://github.com/MustardSeedNetworks/seed/compare/v0.282.14...v0.282.15) (2026-10-27)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.104.5 ([#3705](https://github.com/MustardSeedNetworks/seed/issues/3705)) ([7ee3d47](https://github.com/MustardSeedNetworks/seed/commit/7ee3d47fee40f2c75e633f275e791535d9713dd3))


### Miscellaneous

* **deps:** lock file maintenance ([#3706](https://github.com/MustardSeedNetworks/seed/issues/3706)) ([aceb206](https://github.com/MustardSeedNetworks/seed/commit/aceb2064a1be64daae846880ce16b277ba352054))
* **deps:** lock file maintenance ([#3708](https://github.com/MustardSeedNetworks/seed/issues/3708)) ([9c8f097](https://github.com/MustardSeedNetworks/seed/commit/9c8f097c86bc6be6ea38f88350db71dabe7a0b26))

## [0.282.14](https://github.com/MustardSeedNetworks/seed/compare/v0.282.13...v0.282.14) (2026-10-26)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.3 ([#3696](https://github.com/MustardSeedNetworks/seed/issues/3696)) ([2123db2](https://github.com/MustardSeedNetworks/seed/commit/2123db2b9fb1f18217cc3932cb0e13870404a03d))


### Miscellaneous

* **deps:** lock file maintenance ([#3703](https://github.com/MustardSeedNetworks/seed/issues/3703)) ([364a62f](https://github.com/MustardSeedNetworks/seed/commit/364a62fe939256cb238f334386804ab274a0443b))

## [0.282.13](https://github.com/MustardSeedNetworks/seed/compare/v0.282.12...v0.282.13) (2026-10-26)


### Bug Fixes

* **deps:** update module github.com/mustardseednetworks/foundation to v0.13.6 ([#3689](https://github.com/MustardSeedNetworks/seed/issues/3689)) ([6d0a362](https://github.com/MustardSeedNetworks/seed/commit/6d0a362471863f82ecae52807a5f4cb93fcc0e6d))


### Code Refactoring

* **auth:** run passkeys through foundation pkg/passkey (D-SEED-114) ([#3645](https://github.com/MustardSeedNetworks/seed/issues/3645)) ([1cb963d](https://github.com/MustardSeedNetworks/seed/commit/1cb963dd9087ec8f6226c65a9a4a815bcd8aaef3))

## [0.282.12](https://github.com/MustardSeedNetworks/seed/compare/v0.282.11...v0.282.12) (2026-10-25)


### Miscellaneous

* **deps:** update commitlint monorepo to v21.2.4 ([#3697](https://github.com/MustardSeedNetworks/seed/issues/3697)) ([2a4f27a](https://github.com/MustardSeedNetworks/seed/commit/2a4f27a91742b7669952a3bcb1d0ff01764753a9))
* **deps:** update dependency postcss to v8.5.31 ([#3699](https://github.com/MustardSeedNetworks/seed/issues/3699)) ([3bd8a36](https://github.com/MustardSeedNetworks/seed/commit/3bd8a36616585b70c3e219049de709a5d8f76718))

## [0.282.11](https://github.com/MustardSeedNetworks/seed/compare/v0.282.10...v0.282.11) (2026-10-24)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.0 ([#3691](https://github.com/MustardSeedNetworks/seed/issues/3691)) ([d65c0f5](https://github.com/MustardSeedNetworks/seed/commit/d65c0f5970fd805017cb785d1abbcc31090abbbf))


### Miscellaneous

* **deps:** lock file maintenance ([#3693](https://github.com/MustardSeedNetworks/seed/issues/3693)) ([886220b](https://github.com/MustardSeedNetworks/seed/commit/886220b410a6fde94b64ba073c7e851e46a4abbf))

## [0.282.10](https://github.com/MustardSeedNetworks/seed/compare/v0.282.9...v0.282.10) (2026-10-24)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.104.4 ([#3690](https://github.com/MustardSeedNetworks/seed/issues/3690)) ([000b224](https://github.com/MustardSeedNetworks/seed/commit/000b224cb376f3815f14788b7adc5d651809b39a))
* **deps:** update dependency react-i18next to v17.1.0 ([#3692](https://github.com/MustardSeedNetworks/seed/issues/3692)) ([7a1c555](https://github.com/MustardSeedNetworks/seed/commit/7a1c5559ffe67c721b1f0ba82ff3fe6763989439))

## [0.282.9](https://github.com/MustardSeedNetworks/seed/compare/v0.282.8...v0.282.9) (2026-10-24)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.0.21 ([#3685](https://github.com/MustardSeedNetworks/seed/issues/3685)) ([a5b5775](https://github.com/MustardSeedNetworks/seed/commit/a5b57753065474b87bb5f3016a1c8088e97425af))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.13.5 ([#3686](https://github.com/MustardSeedNetworks/seed/issues/3686)) ([a62eb5b](https://github.com/MustardSeedNetworks/seed/commit/a62eb5b77338f1178e7375bb4fe01f3ebfd78045))


### Miscellaneous

* **deps:** lock file maintenance ([#3687](https://github.com/MustardSeedNetworks/seed/issues/3687)) ([576b361](https://github.com/MustardSeedNetworks/seed/commit/576b3617b934df3f7da5110026f7802b717feac7))

## [0.282.8](https://github.com/MustardSeedNetworks/seed/compare/v0.282.7...v0.282.8) (2026-10-24)


### Bug Fixes

* **deps:** update dependency @hookform/resolvers to v5.9.2 ([#3680](https://github.com/MustardSeedNetworks/seed/issues/3680)) ([51a8a2c](https://github.com/MustardSeedNetworks/seed/commit/51a8a2c51d8fdb65e83adf01621973f7ed332e0b))
* **deps:** update dependency lucide-react to v1.59.0 ([#3681](https://github.com/MustardSeedNetworks/seed/issues/3681)) ([febc983](https://github.com/MustardSeedNetworks/seed/commit/febc9835510d7859c7f1db29220e5d790771c084))


### Miscellaneous

* **deps:** lock file maintenance ([#3682](https://github.com/MustardSeedNetworks/seed/issues/3682)) ([fa9a10a](https://github.com/MustardSeedNetworks/seed/commit/fa9a10af95048b9f70360d67d5631e0de8f170fb))
* **deps:** lock file maintenance ([#3684](https://github.com/MustardSeedNetworks/seed/issues/3684)) ([b3755ce](https://github.com/MustardSeedNetworks/seed/commit/b3755ce678a3e59aedcbe14465b2b7bb4d799322))

## [0.282.7](https://github.com/MustardSeedNetworks/seed/compare/v0.282.6...v0.282.7) (2026-10-24)


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.21 ([#3674](https://github.com/MustardSeedNetworks/seed/issues/3674)) ([b897946](https://github.com/MustardSeedNetworks/seed/commit/b8979467b4550be79fdc0a0ef6dd58729013b9c7))
* **deps:** update dependency react-i18next to v17.0.20 ([#3675](https://github.com/MustardSeedNetworks/seed/issues/3675)) ([c7a659b](https://github.com/MustardSeedNetworks/seed/commit/c7a659bd54b18e94a9e466f3569fa6526e46761f))


### Miscellaneous

* **deps:** lock file maintenance ([#3677](https://github.com/MustardSeedNetworks/seed/issues/3677)) ([2c1a8a8](https://github.com/MustardSeedNetworks/seed/commit/2c1a8a88ad31fa38c5afe2107f90616d40d3b2dc))
* **deps:** lock file maintenance ([#3679](https://github.com/MustardSeedNetworks/seed/issues/3679)) ([7c2a875](https://github.com/MustardSeedNetworks/seed/commit/7c2a87547093ef99cbc140f7beacd58850790946))
* **deps:** update dependency fast-uri to v4.2.3 [security] ([#3678](https://github.com/MustardSeedNetworks/seed/issues/3678)) ([afacaff](https://github.com/MustardSeedNetworks/seed/commit/afacaff442d9b7f4c2cac0c666626e832911300f))
* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.15.0 ([#3672](https://github.com/MustardSeedNetworks/seed/issues/3672)) ([8f3a413](https://github.com/MustardSeedNetworks/seed/commit/8f3a413b20e53fd0efd88d675ffc9f3f99bd0ab8))

## [0.282.6](https://github.com/MustardSeedNetworks/seed/compare/v0.282.5...v0.282.6) (2026-10-23)


### Bug Fixes

* **deps:** update dependency i18next to v26.4.7 ([#3669](https://github.com/MustardSeedNetworks/seed/issues/3669)) ([56dcafd](https://github.com/MustardSeedNetworks/seed/commit/56dcafd1b891fbc4074521a5e156a784b52e20ba))
* **deps:** update dependency react-i18next to v17.0.19 ([#3670](https://github.com/MustardSeedNetworks/seed/issues/3670)) ([b792cfc](https://github.com/MustardSeedNetworks/seed/commit/b792cfcacf72fd2a5282cd5f1a031eaf89bbdb27))

## [0.282.5](https://github.com/MustardSeedNetworks/seed/compare/v0.282.4...v0.282.5) (2026-10-23)


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.20 ([#3658](https://github.com/MustardSeedNetworks/seed/issues/3658)) ([3debf37](https://github.com/MustardSeedNetworks/seed/commit/3debf3735555572fb106c8a950dd952f8e26a21b))
* **deps:** update dependency lucide-react to v1.58.0 ([#3667](https://github.com/MustardSeedNetworks/seed/issues/3667)) ([6924674](https://github.com/MustardSeedNetworks/seed/commit/6924674b3f0259054f225d912fc123a11c7ce813))


### Miscellaneous

* **deps:** lock file maintenance ([#3663](https://github.com/MustardSeedNetworks/seed/issues/3663)) ([bef77c1](https://github.com/MustardSeedNetworks/seed/commit/bef77c1fd397b8f66a57c6ed7ba6553cc2970ab6))
* **deps:** lock file maintenance ([#3668](https://github.com/MustardSeedNetworks/seed/issues/3668)) ([d8e4fe3](https://github.com/MustardSeedNetworks/seed/commit/d8e4fe36f2a17703b009498b1ea67fc4d703b09c))

## [0.282.4](https://github.com/MustardSeedNetworks/seed/compare/v0.282.3...v0.282.4) (2026-10-23)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.0.18 ([#3660](https://github.com/MustardSeedNetworks/seed/issues/3660)) ([9fe04f4](https://github.com/MustardSeedNetworks/seed/commit/9fe04f437457019f6aae5f996400c0632274345b))


### Miscellaneous

* **deps:** update dependency js-yaml to v5.5.0 ([#3661](https://github.com/MustardSeedNetworks/seed/issues/3661)) ([dd07da3](https://github.com/MustardSeedNetworks/seed/commit/dd07da3374f0cd07df43f491ee212d7905860a84))

## [0.282.3](https://github.com/MustardSeedNetworks/seed/compare/v0.282.2...v0.282.3) (2026-10-23)


### Bug Fixes

* **deps:** update dependency i18next to v26.4.6 ([#3659](https://github.com/MustardSeedNetworks/seed/issues/3659)) ([467f0bd](https://github.com/MustardSeedNetworks/seed/commit/467f0bdfbd9d92c243b5445bebe20e1b7f585ea2))


### Miscellaneous

* **deps:** update mustardseednetworks/.github action to v1.14.0 ([#3662](https://github.com/MustardSeedNetworks/seed/issues/3662)) ([9418565](https://github.com/MustardSeedNetworks/seed/commit/9418565c385babbb2742b69ac5cbe3598b75ba99))
* **deps:** update npm to v12.2.1 ([#3657](https://github.com/MustardSeedNetworks/seed/issues/3657)) ([7eab975](https://github.com/MustardSeedNetworks/seed/commit/7eab9752d4dcd30c773582f2f48025c44ec636f7))

## [0.282.2](https://github.com/MustardSeedNetworks/seed/compare/v0.282.1...v0.282.2) (2026-10-22)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.104.3 ([#3653](https://github.com/MustardSeedNetworks/seed/issues/3653)) ([09b0c31](https://github.com/MustardSeedNetworks/seed/commit/09b0c31096f6056bb95703a5ca265d063c1b1db3))

## [0.282.1](https://github.com/MustardSeedNetworks/seed/compare/v0.282.0...v0.282.1) (2026-10-22)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.57.0 ([#3636](https://github.com/MustardSeedNetworks/seed/issues/3636)) ([a7859ca](https://github.com/MustardSeedNetworks/seed/commit/a7859ca6a95bba138160b3f60ce9adca58a9b8c7))


### Miscellaneous

* **deps:** lock file maintenance ([#3633](https://github.com/MustardSeedNetworks/seed/issues/3633)) ([c396e2d](https://github.com/MustardSeedNetworks/seed/commit/c396e2d402bb5784d26e2b58b3b72de801fb55cf))
* **deps:** update dependency jsdom to v30.1.3 ([#3652](https://github.com/MustardSeedNetworks/seed/issues/3652)) ([7fac21a](https://github.com/MustardSeedNetworks/seed/commit/7fac21a7892a81fab7edeea3496bc7d173b6c8db))
* **deps:** update github/codeql-action action to v4.39.0 ([#3654](https://github.com/MustardSeedNetworks/seed/issues/3654)) ([dd163b8](https://github.com/MustardSeedNetworks/seed/commit/dd163b8fd5672fce6b6624d397ee8dac8e694c52))

## [0.282.0](https://github.com/MustardSeedNetworks/seed/compare/v0.281.8...v0.282.0) (2026-10-22)


### Features

* **deviceconfig:** stage Junos packages with request system software add ([#3642](https://github.com/MustardSeedNetworks/seed/issues/3642)) ([daf6ecc](https://github.com/MustardSeedNetworks/seed/commit/daf6ecc3d01445e2ad36fcca53e85ad0e44ee2a6))
* **ui:** ask the EoX feed question during first-run setup ([#3637](https://github.com/MustardSeedNetworks/seed/issues/3637)) ([e303d73](https://github.com/MustardSeedNetworks/seed/commit/e303d7375879da50b471e34bc18ab06e2f716747))
* **ui:** show IP SLA operations and their trend on an IP SLA page ([#3643](https://github.com/MustardSeedNetworks/seed/issues/3643)) ([d10fcf1](https://github.com/MustardSeedNetworks/seed/commit/d10fcf1d1aabbda4cb9f34ae04d22ded705587e5)), closes [#3464](https://github.com/MustardSeedNetworks/seed/issues/3464)


### Bug Fixes

* **deps:** build with go1.27.3 for GO-2026-6809 ([#3641](https://github.com/MustardSeedNetworks/seed/issues/3641)) ([f1be71e](https://github.com/MustardSeedNetworks/seed/commit/f1be71eb489c824a329938024872b2337edf1116)), closes [#3640](https://github.com/MustardSeedNetworks/seed/issues/3640)
* **deps:** update dependency i18next to v26.4.5 ([#3650](https://github.com/MustardSeedNetworks/seed/issues/3650)) ([03fab0b](https://github.com/MustardSeedNetworks/seed/commit/03fab0b3597e64503edf4db13bb1e2262a2a88a7))
* **deps:** update dependency lucide-react to v1.56.0 ([#3632](https://github.com/MustardSeedNetworks/seed/issues/3632)) ([61d5b5c](https://github.com/MustardSeedNetworks/seed/commit/61d5b5cecc52210bdac1cfce435e4a43e48817be))
* **discovery:** log a subscriber panic and record why each recover stays local ([#3648](https://github.com/MustardSeedNetworks/seed/issues/3648)) ([5062cf0](https://github.com/MustardSeedNetworks/seed/commit/5062cf0776837fbd593081aec00d717c07c84314)), closes [#3647](https://github.com/MustardSeedNetworks/seed/issues/3647)


### Code Refactoring

* **auth:** hash passwords through foundation pkg/password ([#3639](https://github.com/MustardSeedNetworks/seed/issues/3639)) ([926d023](https://github.com/MustardSeedNetworks/seed/commit/926d0238f13f59702dbff9fbbffccc3d901bd711)), closes [#3638](https://github.com/MustardSeedNetworks/seed/issues/3638)


### Miscellaneous

* **deps:** update node.js to v26.12.0 ([#3634](https://github.com/MustardSeedNetworks/seed/issues/3634)) ([c71a33b](https://github.com/MustardSeedNetworks/seed/commit/c71a33b4d9abafeff4eb098f959452adf0630add))

## [0.281.8](https://github.com/MustardSeedNetworks/seed/compare/v0.281.7...v0.281.8) (2026-10-21)


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.19 ([#3631](https://github.com/MustardSeedNetworks/seed/issues/3631)) ([823c28b](https://github.com/MustardSeedNetworks/seed/commit/823c28b6b951193ab76aa3eea7e09c11635bf9ae))


### Miscellaneous

* **deps:** update module honnef.co/go/tools to v0.8.2 ([#3621](https://github.com/MustardSeedNetworks/seed/issues/3621)) ([d39b2a6](https://github.com/MustardSeedNetworks/seed/commit/d39b2a65788a62f59f34e4d67812999ad18a2a98))

## [0.281.7](https://github.com/MustardSeedNetworks/seed/compare/v0.281.6...v0.281.7) (2026-10-20)


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.17 ([#3623](https://github.com/MustardSeedNetworks/seed/issues/3623)) ([6d9e512](https://github.com/MustardSeedNetworks/seed/commit/6d9e51227c7e7994c9ccc332fb8a5b0c4fa45a48))


### Miscellaneous

* **deps:** lock file maintenance ([#3626](https://github.com/MustardSeedNetworks/seed/issues/3626)) ([62f65fd](https://github.com/MustardSeedNetworks/seed/commit/62f65fd910faada493c740fb2292972799798112))
* **deps:** lock file maintenance ([#3629](https://github.com/MustardSeedNetworks/seed/issues/3629)) ([a206f8d](https://github.com/MustardSeedNetworks/seed/commit/a206f8dd9b2e01419256a6a80448d5bb152726e4))
* **deps:** update actions/create-github-app-token action to v3.3.0 ([#3624](https://github.com/MustardSeedNetworks/seed/issues/3624)) ([1a683e0](https://github.com/MustardSeedNetworks/seed/commit/1a683e0b67454dd9e94235b6fb31b017a9ee5624))
* **deps:** update dependency @chromatic-com/storybook to v5.5.1 ([#3625](https://github.com/MustardSeedNetworks/seed/issues/3625)) ([5270701](https://github.com/MustardSeedNetworks/seed/commit/527070109a77afd0dbc594e0f7d1b857942efb99))
* **deps:** update storybook monorepo to v10.6.2 ([#3622](https://github.com/MustardSeedNetworks/seed/issues/3622)) ([16a9a25](https://github.com/MustardSeedNetworks/seed/commit/16a9a25bf62c641feebe0a7b9fd7ca0b73cd8873))

## [0.281.6](https://github.com/MustardSeedNetworks/seed/compare/v0.281.5...v0.281.6) (2026-10-20)


### Miscellaneous

* **deps:** update dependency postcss to v8.5.30 ([#3619](https://github.com/MustardSeedNetworks/seed/issues/3619)) ([6edba8a](https://github.com/MustardSeedNetworks/seed/commit/6edba8a121ad6beb1d08e91c7a487a4e8b9b1bf2))
* **deps:** update frontend toolchain to v5.0.4 ([#3620](https://github.com/MustardSeedNetworks/seed/issues/3620)) ([fcf406e](https://github.com/MustardSeedNetworks/seed/commit/fcf406ef9968b20e5e99668017ee7bd7eb61d20f))

## [0.281.5](https://github.com/MustardSeedNetworks/seed/compare/v0.281.4...v0.281.5) (2026-10-20)


### Bug Fixes

* **deps:** update dependency i18next to v26.4.4 ([#3617](https://github.com/MustardSeedNetworks/seed/issues/3617)) ([f559cdd](https://github.com/MustardSeedNetworks/seed/commit/f559cddc45d64d83c60d596ef9e4f402ac8592dc))

## [0.281.4](https://github.com/MustardSeedNetworks/seed/compare/v0.281.3...v0.281.4) (2026-10-19)


### Miscellaneous

* **deps:** lock file maintenance ([#3615](https://github.com/MustardSeedNetworks/seed/issues/3615)) ([910486f](https://github.com/MustardSeedNetworks/seed/commit/910486f7a68d049ccf44a30f05ef5a79100bc57e))
* **deps:** update ossf/scorecard-action action to v2.5.0 ([#3614](https://github.com/MustardSeedNetworks/seed/issues/3614)) ([7d9eda9](https://github.com/MustardSeedNetworks/seed/commit/7d9eda9d03bb32a8f8da2473d7d864a8c8e52ca2))

## [0.281.3](https://github.com/MustardSeedNetworks/seed/compare/v0.281.2...v0.281.3) (2026-10-18)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.104.2 ([#3611](https://github.com/MustardSeedNetworks/seed/issues/3611)) ([4eeb06c](https://github.com/MustardSeedNetworks/seed/commit/4eeb06c874f2394b958013c25d1293169d692181))
* **deps:** update module github.com/pressly/goose/v3 to v3.29.0 ([#3612](https://github.com/MustardSeedNetworks/seed/issues/3612)) ([79984b6](https://github.com/MustardSeedNetworks/seed/commit/79984b611519878a8b0fe9cc2ff24165424b2d67))

## [0.281.2](https://github.com/MustardSeedNetworks/seed/compare/v0.281.1...v0.281.2) (2026-10-18)


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.15 ([#3609](https://github.com/MustardSeedNetworks/seed/issues/3609)) ([c6294b1](https://github.com/MustardSeedNetworks/seed/commit/c6294b161319cca79ffae5f6a24f86e631b3deef))
* **deps:** update dependency react-hook-form to v7.90.0 ([#3610](https://github.com/MustardSeedNetworks/seed/issues/3610)) ([82d0ef8](https://github.com/MustardSeedNetworks/seed/commit/82d0ef8f2d444698363f0ecca725a15308f8cd74))


### Miscellaneous

* **deps:** lock file maintenance ([#3607](https://github.com/MustardSeedNetworks/seed/issues/3607)) ([011a7cb](https://github.com/MustardSeedNetworks/seed/commit/011a7cb1145a44b3e9d83ebc79eef84e3229c5b4))

## [0.281.1](https://github.com/MustardSeedNetworks/seed/compare/v0.281.0...v0.281.1) (2026-10-18)


### Miscellaneous

* **deps:** lock file maintenance ([#3604](https://github.com/MustardSeedNetworks/seed/issues/3604)) ([8dbc8aa](https://github.com/MustardSeedNetworks/seed/commit/8dbc8aae1fbe3331db92bf3d8d2b55913f82a1fa))
* **deps:** update module golang.org/x/vuln to v1.9.0 ([#3606](https://github.com/MustardSeedNetworks/seed/issues/3606)) ([f1e1776](https://github.com/MustardSeedNetworks/seed/commit/f1e177629a7de63450ca6e13303e0d6f94d58384))

## [0.281.0](https://github.com/MustardSeedNetworks/seed/compare/v0.280.0...v0.281.0) (2026-10-17)


### Features

* **bluetooth:** scan Bluetooth LE devices on macOS through the helper (P-E3) ([#3601](https://github.com/MustardSeedNetworks/seed/issues/3601)) ([f9481db](https://github.com/MustardSeedNetworks/seed/commit/f9481db24782e3566e1bf672f59df4775fbf271d))
* **ui:** show hardware end-of-life status on a lifecycle page ([#3600](https://github.com/MustardSeedNetworks/seed/issues/3600)) ([0c8aeda](https://github.com/MustardSeedNetworks/seed/commit/0c8aeda88ee3b1a2d7f650f9cd5183c71f14abb0)), closes [#3460](https://github.com/MustardSeedNetworks/seed/issues/3460)


### Bug Fixes

* **ci:** keep merge-queue runs green when SARIF upload and CI Complete race ([#3598](https://github.com/MustardSeedNetworks/seed/issues/3598)) ([d3280e0](https://github.com/MustardSeedNetworks/seed/commit/d3280e0603dd52faee5a97f8a3978ccd86d1168c))

## [0.280.0](https://github.com/MustardSeedNetworks/seed/compare/v0.279.0...v0.280.0) (2026-10-17)


### Features

* **deviceconfig:** stage images on IOS and EOS devices (P-D3) ([#3597](https://github.com/MustardSeedNetworks/seed/issues/3597)) ([ca7c4a1](https://github.com/MustardSeedNetworks/seed/commit/ca7c4a11285842f5ab35d9e03cfd01d8324f7ffa))


### Miscellaneous

* **deps:** update dependency fast-uri to v4.2.2 ([#3594](https://github.com/MustardSeedNetworks/seed/issues/3594)) ([eff9cb6](https://github.com/MustardSeedNetworks/seed/commit/eff9cb6001dbf76cb03116834223f6b5dc419aeb))

## [0.279.0](https://github.com/MustardSeedNetworks/seed/compare/v0.278.0...v0.279.0) (2026-10-17)


### Features

* **deviceconfig:** upload operating system images with the vendor hash (P-D3) ([#3593](https://github.com/MustardSeedNetworks/seed/issues/3593)) ([9b495f0](https://github.com/MustardSeedNetworks/seed/commit/9b495f02c844e667823a56f1b2967a12216eda0d))
* **ui:** show subnet and DHCP scope utilization on an IP addresses page ([#3590](https://github.com/MustardSeedNetworks/seed/issues/3590)) ([b8ea57b](https://github.com/MustardSeedNetworks/seed/commit/b8ea57b5a394169fb37ece42fc77b55b96cbfbe8))

## [0.278.0](https://github.com/MustardSeedNetworks/seed/compare/v0.277.1...v0.278.0) (2026-10-17)


### Features

* **deviceconfig:** replace an IOS configuration over SCP (P-D3) ([#3584](https://github.com/MustardSeedNetworks/seed/issues/3584)) ([92c0458](https://github.com/MustardSeedNetworks/seed/commit/92c04583ec8dcdd5fdc09e949f7786ad1827ab07))
* **ui:** manage configuration backup devices from device configs ([#3582](https://github.com/MustardSeedNetworks/seed/issues/3582)) ([1b1e897](https://github.com/MustardSeedNetworks/seed/commit/1b1e897fc65adf4b774d431b925aab2607c932b1))


### Bug Fixes

* **probe:** record nothing for a probe run that Stop cancels ([#3588](https://github.com/MustardSeedNetworks/seed/issues/3588)) ([3c4baf2](https://github.com/MustardSeedNetworks/seed/commit/3c4baf21214e68710716c066693cbe65d54d1012)), closes [#3586](https://github.com/MustardSeedNetworks/seed/issues/3586)


### Miscellaneous

* **deps:** lock file maintenance ([#3587](https://github.com/MustardSeedNetworks/seed/issues/3587)) ([19f678e](https://github.com/MustardSeedNetworks/seed/commit/19f678e3d52e0bcea183a3341c4931177941f543))

## [0.277.1](https://github.com/MustardSeedNetworks/seed/compare/v0.277.0...v0.277.1) (2026-10-17)


### Bug Fixes

* **deps:** update dependency i18next to v26.4.3 ([#3580](https://github.com/MustardSeedNetworks/seed/issues/3580)) ([5b1d3fa](https://github.com/MustardSeedNetworks/seed/commit/5b1d3fa63036cc0052a6b069768496b02c779a4b))
* **deps:** update dependency lucide-react to v1.55.0 ([#3581](https://github.com/MustardSeedNetworks/seed/issues/3581)) ([2680174](https://github.com/MustardSeedNetworks/seed/commit/268017455d467fe223cd9dd4b895c2081cbaf456))

## [0.277.0](https://github.com/MustardSeedNetworks/seed/compare/v0.276.0...v0.277.0) (2026-10-17)


### Features

* **deviceconfig:** apply a push plan on EOS and IOS (P-D3) ([#3579](https://github.com/MustardSeedNetworks/seed/issues/3579)) ([3dc4ccc](https://github.com/MustardSeedNetworks/seed/commit/3dc4ccce7a41cbb1f9adc7e3a727d35429aff008))
* **deviceconfig:** apply a push plan on Junos and NETCONF (P-D3) ([#3576](https://github.com/MustardSeedNetworks/seed/issues/3576)) ([aec3926](https://github.com/MustardSeedNetworks/seed/commit/aec3926fb745c17ece9b7b56ae3a77bf9bb0e373))
* **ui:** add the TFTP session card to device configs ([#3578](https://github.com/MustardSeedNetworks/seed/issues/3578)) ([7e4a266](https://github.com/MustardSeedNetworks/seed/commit/7e4a26645a50e43d80d8a1e971c4da3c11c1ec64)), closes [#3124](https://github.com/MustardSeedNetworks/seed/issues/3124)

## [0.276.0](https://github.com/MustardSeedNetworks/seed/compare/v0.275.0...v0.276.0) (2026-10-17)


### Features

* **deviceconfig:** dry-run a push on Junos and EOS (P-D3) ([#3573](https://github.com/MustardSeedNetworks/seed/issues/3573)) ([a812dd4](https://github.com/MustardSeedNetworks/seed/commit/a812dd4080feb646433d4f2512c2edbf6e9ec0a3))


### Bug Fixes

* **ui:** port-scan every discovered device, three at a time ([#3575](https://github.com/MustardSeedNetworks/seed/issues/3575)) ([dd715ed](https://github.com/MustardSeedNetworks/seed/commit/dd715ed5497f638bf3d36802c0123935f2cda51f)), closes [#3092](https://github.com/MustardSeedNetworks/seed/issues/3092)


### Miscellaneous

* **deps:** update dependency msw to v3.0.3 ([#3572](https://github.com/MustardSeedNetworks/seed/issues/3572)) ([5ad6808](https://github.com/MustardSeedNetworks/seed/commit/5ad6808e213218cb62be82a539964aff3e2b0ff8))

## [0.275.0](https://github.com/MustardSeedNetworks/seed/compare/v0.274.0...v0.275.0) (2026-10-17)


### Features

* **deviceconfig:** plan a configuration push as a dry run (P-D3) ([#3571](https://github.com/MustardSeedNetworks/seed/issues/3571)) ([ff2b10b](https://github.com/MustardSeedNetworks/seed/commit/ff2b10b2c599002f37832a9d184b0a56e6fd554c))


### Documentation

* **adr:** record the configuration push design (ADR-0035) ([#3568](https://github.com/MustardSeedNetworks/seed/issues/3568)) ([6bfe090](https://github.com/MustardSeedNetworks/seed/commit/6bfe090749b60da8768ab551c876c920d2d35907))

## [0.274.0](https://github.com/MustardSeedNetworks/seed/compare/v0.273.0...v0.274.0) (2026-10-17)


### Features

* **alerts:** send alerts to an SNMP trap receiver ([#3561](https://github.com/MustardSeedNetworks/seed/issues/3561)) ([84a369e](https://github.com/MustardSeedNetworks/seed/commit/84a369e81609963e270a6402e39a060da5fa95d8)), closes [#3037](https://github.com/MustardSeedNetworks/seed/issues/3037)
* **snmptrap:** accept SNMPv3 informs as an authoritative engine ([#3567](https://github.com/MustardSeedNetworks/seed/issues/3567)) ([cce002b](https://github.com/MustardSeedNetworks/seed/commit/cce002b353aff99958c8237ac54b215794b367f2)), closes [#1376](https://github.com/MustardSeedNetworks/seed/issues/1376)


### Bug Fixes

* **deps:** update dependency @tanstack/react-virtual to v3.14.14 ([#3564](https://github.com/MustardSeedNetworks/seed/issues/3564)) ([e41b39a](https://github.com/MustardSeedNetworks/seed/commit/e41b39a4f437235cdd3f76cf26277ec14f009793))
* **deps:** update go dependencies ([#3565](https://github.com/MustardSeedNetworks/seed/issues/3565)) ([117f5f2](https://github.com/MustardSeedNetworks/seed/commit/117f5f2d09ff5ab75a64cbddd442a5ee2d1f2a04))


### Miscellaneous

* **deps:** lock file maintenance ([#3566](https://github.com/MustardSeedNetworks/seed/issues/3566)) ([a582298](https://github.com/MustardSeedNetworks/seed/commit/a5822989eca3fa6177138f9b00571c63966bf603))
* **deps:** update dependency @types/node to v26.6.5 ([#3563](https://github.com/MustardSeedNetworks/seed/issues/3563)) ([70b1cf3](https://github.com/MustardSeedNetworks/seed/commit/70b1cf36f631d09f3657c220db181d48d8e9b30a))

## [0.273.0](https://github.com/MustardSeedNetworks/seed/compare/v0.272.1...v0.273.0) (2026-10-16)


### Features

* **autotest:** keep each run and export it with jack label and asset tag (P-E2) ([#3558](https://github.com/MustardSeedNetworks/seed/issues/3558)) ([057f17b](https://github.com/MustardSeedNetworks/seed/commit/057f17ba35e24ce6e26e12e4499088d3254ba50b)), closes [#3557](https://github.com/MustardSeedNetworks/seed/issues/3557)


### Continuous Integration

* call shared product workflows for the common jobs ([#3551](https://github.com/MustardSeedNetworks/seed/issues/3551)) ([ca2d502](https://github.com/MustardSeedNetworks/seed/commit/ca2d5027a1ec0d57fae757833a4e63dbe0ee586c))

## [0.272.1](https://github.com/MustardSeedNetworks/seed/compare/v0.272.0...v0.272.1) (2026-10-16)


### Bug Fixes

* **license:** adopt foundation v0.9.3 device fingerprint ([#3556](https://github.com/MustardSeedNetworks/seed/issues/3556)) ([2ab8518](https://github.com/MustardSeedNetworks/seed/commit/2ab851808f72ecf15fca631fdbb6548fcbf0aa2f)), closes [#3554](https://github.com/MustardSeedNetworks/seed/issues/3554)
* **netif:** read macOS carrier from media status, not IFF_RUNNING ([#3553](https://github.com/MustardSeedNetworks/seed/issues/3553)) ([497ef35](https://github.com/MustardSeedNetworks/seed/commit/497ef35d206ea343f7b180affc0b8f6d40c07e0a)), closes [#3552](https://github.com/MustardSeedNetworks/seed/issues/3552)


### Continuous Integration

* replace the push-to-main suite with a smoke result ([#3550](https://github.com/MustardSeedNetworks/seed/issues/3550)) ([6c21423](https://github.com/MustardSeedNetworks/seed/commit/6c21423fa60e44eef240ee2f5698d0f24c2b77b5))

## [0.272.0](https://github.com/MustardSeedNetworks/seed/compare/v0.271.0...v0.272.0) (2026-10-16)


### Features

* **inventory:** read Windows inventory over WS-Management (P-D11) ([#3516](https://github.com/MustardSeedNetworks/seed/issues/3516)) ([affe6a2](https://github.com/MustardSeedNetworks/seed/commit/affe6a29db22b30f437a3bb44d5f49cfc58b66bd))
* **snmp:** walk any OID subtree of a polling target with resolved names (P-E5) ([#3548](https://github.com/MustardSeedNetworks/seed/issues/3548)) ([368a99b](https://github.com/MustardSeedNetworks/seed/commit/368a99b90ed9a4e7e6f836b5efcbfd375ff829d4))

## [0.271.0](https://github.com/MustardSeedNetworks/seed/compare/v0.270.0...v0.271.0) (2026-10-16)


### Features

* **bluetooth:** keep devices and their first-seen time across scans (P-E3) ([#3543](https://github.com/MustardSeedNetworks/seed/issues/3543)) ([8da5130](https://github.com/MustardSeedNetworks/seed/commit/8da5130211bb054aa7a877929490b5f8e84af874))


### Miscellaneous

* **deps:** update dependency axe-core to v4.14.0 ([#3354](https://github.com/MustardSeedNetworks/seed/issues/3354)) ([368f7b1](https://github.com/MustardSeedNetworks/seed/commit/368f7b1917af479a3b8b7c1c9391da3afab62753))
* **deps:** update frontend toolchain ([#3185](https://github.com/MustardSeedNetworks/seed/issues/3185)) ([e259ca8](https://github.com/MustardSeedNetworks/seed/commit/e259ca8202e95c76fd322d382f2040f174b25d5d))

## [0.270.0](https://github.com/MustardSeedNetworks/seed/compare/v0.269.0...v0.270.0) (2026-10-16)


### Features

* **bluetooth:** discover devices over the kernel management interface (P-E3) ([#3539](https://github.com/MustardSeedNetworks/seed/issues/3539)) ([50b1656](https://github.com/MustardSeedNetworks/seed/commit/50b1656f5f6bf4141fa1279193afd5d688beb628))


### Bug Fixes

* **dhcp:** read systemd-networkd leases on Linux ([#3536](https://github.com/MustardSeedNetworks/seed/issues/3536)) ([3019294](https://github.com/MustardSeedNetworks/seed/commit/301929400d5b4bb18b7656b47bc81f81bd79ca1c)), closes [#3530](https://github.com/MustardSeedNetworks/seed/issues/3530)
* **discovery:** run the post-sweep observer on its own deadline ([#3541](https://github.com/MustardSeedNetworks/seed/issues/3541)) ([b95e595](https://github.com/MustardSeedNetworks/seed/commit/b95e59527ef9abf2a02d21592a47511786628089)), closes [#3540](https://github.com/MustardSeedNetworks/seed/issues/3540)

## [0.269.0](https://github.com/MustardSeedNetworks/seed/compare/v0.268.0...v0.269.0) (2026-10-16)


### Features

* **autotest:** run the DNS and internet stages through the interface under test ([#3535](https://github.com/MustardSeedNetworks/seed/issues/3535)) ([6ec2e2d](https://github.com/MustardSeedNetworks/seed/commit/6ec2e2dc9bb4593b1c2921d43a3a563653efbd3e))


### Bug Fixes

* **deps:** update dependency lucide-react to v1.54.0 ([#3533](https://github.com/MustardSeedNetworks/seed/issues/3533)) ([43dde48](https://github.com/MustardSeedNetworks/seed/commit/43dde486ccc1795117d5bc39685f32df588e05d4))

## [0.268.0](https://github.com/MustardSeedNetworks/seed/compare/v0.267.0...v0.268.0) (2026-10-16)


### Features

* **autotest:** run the wired port checks as one job with one verdict (P-E1) ([#3531](https://github.com/MustardSeedNetworks/seed/issues/3531)) ([57a42cf](https://github.com/MustardSeedNetworks/seed/commit/57a42cf7a2e0006bd3ee1d5b3f91f25f46fd9a2e))


### Tests

* **ui:** take the slow work out of three load-sensitive test timeouts ([#3528](https://github.com/MustardSeedNetworks/seed/issues/3528)) ([c08c9ca](https://github.com/MustardSeedNetworks/seed/commit/c08c9caba6abc155bf67eb7c5c92b76d6dfd8d26)), closes [#3502](https://github.com/MustardSeedNetworks/seed/issues/3502) [#3153](https://github.com/MustardSeedNetworks/seed/issues/3153) [#3105](https://github.com/MustardSeedNetworks/seed/issues/3105)

## [0.267.0](https://github.com/MustardSeedNetworks/seed/compare/v0.266.0...v0.267.0) (2026-10-16)


### Features

* **integrations:** read Palo Alto PAN-OS device state, off until an admin answers (P-D12) ([#3526](https://github.com/MustardSeedNetworks/seed/issues/3526)) ([cd42dc7](https://github.com/MustardSeedNetworks/seed/commit/cd42dc750330936b2716a4b4d05aceabc29cdb01))
* **ui:** show device configuration backups and what changed ([#3514](https://github.com/MustardSeedNetworks/seed/issues/3514)) ([6b3df1b](https://github.com/MustardSeedNetworks/seed/commit/6b3df1b5c7f3650105569afc309d3748ec7d13f3)), closes [#3510](https://github.com/MustardSeedNetworks/seed/issues/3510)


### Miscellaneous

* **deps:** lock file maintenance ([#3525](https://github.com/MustardSeedNetworks/seed/issues/3525)) ([2f4777e](https://github.com/MustardSeedNetworks/seed/commit/2f4777ea76dd9c3bb0eee69e282382b480ded7f9))

## [0.266.0](https://github.com/MustardSeedNetworks/seed/compare/v0.265.0...v0.266.0) (2026-10-16)


### Features

* **integrations:** read Meraki device state, off until an admin answers (P-D12) ([#3520](https://github.com/MustardSeedNetworks/seed/issues/3520)) ([ad5f859](https://github.com/MustardSeedNetworks/seed/commit/ad5f8597ac9592f0c36e07836ff4da0c05b311b8))


### Continuous Integration

* **workflows:** fold the PR hygiene workflows into one ([#3522](https://github.com/MustardSeedNetworks/seed/issues/3522)) ([40b98d7](https://github.com/MustardSeedNetworks/seed/commit/40b98d74149fa0e6b6f48a6043d5d8481fc84201)), closes [#3521](https://github.com/MustardSeedNetworks/seed/issues/3521)


### Miscellaneous

* **deps:** lock file maintenance ([#3517](https://github.com/MustardSeedNetworks/seed/issues/3517)) ([6e698fb](https://github.com/MustardSeedNetworks/seed/commit/6e698fb7dab35f2b8d35a8989cd36288995eb8a1))

## [0.265.0](https://github.com/MustardSeedNetworks/seed/compare/v0.264.0...v0.265.0) (2026-10-16)


### Features

* **reporting:** scope a scheduled report to a device group (P-D10) ([#3498](https://github.com/MustardSeedNetworks/seed/issues/3498)) ([5a2faa8](https://github.com/MustardSeedNetworks/seed/commit/5a2faa84cc357dc92f067431d4d6a5908af08b76)), closes [#3475](https://github.com/MustardSeedNetworks/seed/issues/3475)
* **ui:** manage device groups from a Device groups page ([#3511](https://github.com/MustardSeedNetworks/seed/issues/3511)) ([5666a50](https://github.com/MustardSeedNetworks/seed/commit/5666a5099c4dfceee419385d6cd2342c39f15266))


### Bug Fixes

* **ci:** enqueue the release PR at the front of the merge queue ([#3501](https://github.com/MustardSeedNetworks/seed/issues/3501)) ([25067aa](https://github.com/MustardSeedNetworks/seed/commit/25067aafe37a7ee65885ef54d29ea1801d904c51))


### Code Refactoring

* **api:** split the seven handler and route files over 600 lines ([#3503](https://github.com/MustardSeedNetworks/seed/issues/3503)) ([1ef332e](https://github.com/MustardSeedNetworks/seed/commit/1ef332e74ad157b554c6d5d35af7c6865060b14c))
* **api:** split the six handler test files over 600 lines ([#3505](https://github.com/MustardSeedNetworks/seed/issues/3505)) ([edac584](https://github.com/MustardSeedNetworks/seed/commit/edac58405334b44f1b7ae2055b20f41d9094e882))


### Documentation

* **adr:** record the Windows inventory transport decision (ADR-0034) ([#3507](https://github.com/MustardSeedNetworks/seed/issues/3507)) ([37ea9d8](https://github.com/MustardSeedNetworks/seed/commit/37ea9d824733f7687143ab78b43e83cee21fc3b7))


### Continuous Integration

* **license:** scan PRs only when a dependency manifest changes ([#3509](https://github.com/MustardSeedNetworks/seed/issues/3509)) ([3c34b10](https://github.com/MustardSeedNetworks/seed/commit/3c34b106da37bdba9ebd0c9026e10c99eabd294f)), closes [#3508](https://github.com/MustardSeedNetworks/seed/issues/3508)
* **workflows:** stop PRs the merge queue keeps ejecting ([#3513](https://github.com/MustardSeedNetworks/seed/issues/3513)) ([3aeb84d](https://github.com/MustardSeedNetworks/seed/commit/3aeb84dcb06418b81664281517ef7c5efb1930e7)), closes [#3512](https://github.com/MustardSeedNetworks/seed/issues/3512)

## [0.264.0](https://github.com/MustardSeedNetworks/seed/compare/v0.263.0...v0.264.0) (2026-10-15)


### Features

* **device-groups:** group dashboard summary of members' polls and open alerts (P-D10) ([#3488](https://github.com/MustardSeedNetworks/seed/issues/3488)) ([7c1e654](https://github.com/MustardSeedNetworks/seed/commit/7c1e65491b0c1569bd2a22ed007a52eb5d214298))
* **device-groups:** group polling targets and scope alert rules to a group (P-D10) ([#3478](https://github.com/MustardSeedNetworks/seed/issues/3478)) ([9b499d6](https://github.com/MustardSeedNetworks/seed/commit/9b499d65423537b6cb86cf7e7e52ff48b4c04ee1))
* **lifecycle:** opt-in Cisco EoX feed, off until an admin answers (P-D9) ([#3471](https://github.com/MustardSeedNetworks/seed/issues/3471)) ([44afc6e](https://github.com/MustardSeedNetworks/seed/commit/44afc6e116e9f3aac4599be1cdddba8df54de9dd))
* **reporting:** scope the capacity report to a device group (P-D10) ([#3490](https://github.com/MustardSeedNetworks/seed/issues/3490)) ([d239b09](https://github.com/MustardSeedNetworks/seed/commit/d239b09f16d2e57f9ed26b9f7e91a5833366d72b))
* **reporting:** scope the network summary report to a device group (P-D10) ([#3493](https://github.com/MustardSeedNetworks/seed/issues/3493)) ([6d66944](https://github.com/MustardSeedNetworks/seed/commit/6d66944200616da193951b07ffa9697ab19e9e62))


### Bug Fixes

* **e2e:** hand the root daemon's setup token to the browser run ([#3483](https://github.com/MustardSeedNetworks/seed/issues/3483)) ([3c3ceb1](https://github.com/MustardSeedNetworks/seed/commit/3c3ceb1e3a297e95a9c0edac46fd4eddeded2af5)), closes [#3482](https://github.com/MustardSeedNetworks/seed/issues/3482)
* **install:** make the macOS launchd install path real and its setup check truthful ([#3486](https://github.com/MustardSeedNetworks/seed/issues/3486)) ([bddb085](https://github.com/MustardSeedNetworks/seed/commit/bddb0852a88cc556543af6691b30c81262aa1e0a)), closes [#3465](https://github.com/MustardSeedNetworks/seed/issues/3465)
* **netif:** type interfaces by the platform-aware detection pass ([#3487](https://github.com/MustardSeedNetworks/seed/issues/3487)) ([7c8e9a4](https://github.com/MustardSeedNetworks/seed/commit/7c8e9a474b22d1a491b82895bae735e71958ac38))


### Code Refactoring

* **api:** build the server from a Deps struct and split server.go ([#3492](https://github.com/MustardSeedNetworks/seed/issues/3492)) ([2d9e014](https://github.com/MustardSeedNetworks/seed/commit/2d9e01489ee32fbf30955f7dc283a6af28963bf8))
* **database:** move the reporting repositories out of internal/reporting/store ([#3481](https://github.com/MustardSeedNetworks/seed/issues/3481)) ([d2bef81](https://github.com/MustardSeedNetworks/seed/commit/d2bef814a05bb843b99b2c667f2148fdc8e60628))


### Tests

* **niac:** assert seed raises stp.topology_change from a NIAC topology change ([#3480](https://github.com/MustardSeedNetworks/seed/issues/3480)) ([e407d5a](https://github.com/MustardSeedNetworks/seed/commit/e407d5aebef2b50f6925d663142daa87993f55ac))


### Continuous Integration

* **build:** build the arm64 check in the release's goreleaser-cross image ([#3497](https://github.com/MustardSeedNetworks/seed/issues/3497)) ([d9093ab](https://github.com/MustardSeedNetworks/seed/commit/d9093abd9ed45cad132c3663c620194d7d142d6e)), closes [#3496](https://github.com/MustardSeedNetworks/seed/issues/3496)
* **conformance:** pin ci-conformance to .github v1.14.0 ([#3495](https://github.com/MustardSeedNetworks/seed/issues/3495)) ([f3fdc03](https://github.com/MustardSeedNetworks/seed/commit/f3fdc039d7be2e23b6c9215ae0fb255a154eacea)), closes [#3494](https://github.com/MustardSeedNetworks/seed/issues/3494)


### Miscellaneous

* **deps:** lock file maintenance ([#3489](https://github.com/MustardSeedNetworks/seed/issues/3489)) ([30b3f35](https://github.com/MustardSeedNetworks/seed/commit/30b3f3530d78b099759ba26f4036b7d78a072c0a))
* **deps:** lock file maintenance ([#3491](https://github.com/MustardSeedNetworks/seed/issues/3491)) ([55097b8](https://github.com/MustardSeedNetworks/seed/commit/55097b83a4fb1ec1b7274f5f222605189b8a37e1))

## [0.263.0](https://github.com/MustardSeedNetworks/seed/compare/v0.262.0...v0.263.0) (2026-10-15)


### Features

* **ip-sla:** trend read path and failure alerts for IP-SLA operations (P-D8) ([#3467](https://github.com/MustardSeedNetworks/seed/issues/3467)) ([23d0c53](https://github.com/MustardSeedNetworks/seed/commit/23d0c536315e3a67f14f5fc963686453c9d09f24)), closes [#3463](https://github.com/MustardSeedNetworks/seed/issues/3463)


### Bug Fixes

* **setup:** read the first-run setup token from a host file ([#3469](https://github.com/MustardSeedNetworks/seed/issues/3469)) ([3619be1](https://github.com/MustardSeedNetworks/seed/commit/3619be1bb92509af93c7b34c554c27a8fb9a68ef))


### Code Refactoring

* **api:** hold an opaque app.Persistence instead of the database ([#3474](https://github.com/MustardSeedNetworks/seed/issues/3474)) ([332b722](https://github.com/MustardSeedNetworks/seed/commit/332b7227d7536cbb9f22d7b16e4e51ca16dfbff3))


### Tests

* **discovery:** skip loopback ICMP round trips when the host drops them ([#3477](https://github.com/MustardSeedNetworks/seed/issues/3477)) ([0a8117b](https://github.com/MustardSeedNetworks/seed/commit/0a8117ba1e08e59d5983af51a81883335f6d205d)), closes [#2905](https://github.com/MustardSeedNetworks/seed/issues/2905)


### Miscellaneous

* **deps:** lock file maintenance ([#3473](https://github.com/MustardSeedNetworks/seed/issues/3473)) ([a07f68c](https://github.com/MustardSeedNetworks/seed/commit/a07f68c9692c554ae81c8b39a37db8a8d74144fd))
* **deps:** lock file maintenance ([#3476](https://github.com/MustardSeedNetworks/seed/issues/3476)) ([4e3a8ea](https://github.com/MustardSeedNetworks/seed/commit/4e3a8ea6692ebb3c0c99821f5aaca6f695af5ebd))
* **deps:** update github/codeql-action action to v4.38.3 ([#3470](https://github.com/MustardSeedNetworks/seed/issues/3470)) ([becbf84](https://github.com/MustardSeedNetworks/seed/commit/becbf843bb389e84a9d86c0851c25b138b7c796b))

## [0.262.0](https://github.com/MustardSeedNetworks/seed/compare/v0.261.0...v0.262.0) (2026-10-15)


### Features

* **ip-sla:** read and trend Cisco IP-SLA operations (P-D8) ([#3457](https://github.com/MustardSeedNetworks/seed/issues/3457)) ([a15f9ca](https://github.com/MustardSeedNetworks/seed/commit/a15f9ca56b0d7e9008500b29333b1d91e4195179)), closes [#3455](https://github.com/MustardSeedNetworks/seed/issues/3455)
* **lifecycle:** track Cisco EoX milestones for inventoried hardware (P-D9) ([#3462](https://github.com/MustardSeedNetworks/seed/issues/3462)) ([de31c32](https://github.com/MustardSeedNetworks/seed/commit/de31c32f2244178182164fa1c6f5ce6ecb12a708))


### Miscellaneous

* **deps:** lock file maintenance ([#3458](https://github.com/MustardSeedNetworks/seed/issues/3458)) ([fffe08c](https://github.com/MustardSeedNetworks/seed/commit/fffe08cf672f215be0e468466a83d95239912448))
* **deps:** lock file maintenance ([#3468](https://github.com/MustardSeedNetworks/seed/issues/3468)) ([fe32fca](https://github.com/MustardSeedNetworks/seed/commit/fe32fca8a394dcfeeb4959132e5b1ce808b9625d))
* **deps:** update dependency msw to v3 ([#3163](https://github.com/MustardSeedNetworks/seed/issues/3163)) ([9d2dd93](https://github.com/MustardSeedNetworks/seed/commit/9d2dd93b8a1b4d2d7b75430ca8bcaac923e1ed42))

## [0.261.0](https://github.com/MustardSeedNetworks/seed/compare/v0.260.0...v0.261.0) (2026-10-15)


### Features

* **alerts:** alert on withdrawn and re-routed prefixes (P-D7) ([#3453](https://github.com/MustardSeedNetworks/seed/issues/3453)) ([56390cd](https://github.com/MustardSeedNetworks/seed/commit/56390cd60ed6d29cb2fda7c178e51f089301b53e)), closes [#3451](https://github.com/MustardSeedNetworks/seed/issues/3451)

## [0.260.0](https://github.com/MustardSeedNetworks/seed/compare/v0.259.0...v0.260.0) (2026-10-15)


### Features

* **stp:** spanning-tree monitoring and alerts over BRIDGE-MIB (P-D6) ([#3449](https://github.com/MustardSeedNetworks/seed/issues/3449)) ([dfb4253](https://github.com/MustardSeedNetworks/seed/commit/dfb425383e1e7ff5bcfaa977bfc655f436be8658)), closes [#3448](https://github.com/MustardSeedNetworks/seed/issues/3448)

## [0.259.0](https://github.com/MustardSeedNetworks/seed/compare/v0.258.0...v0.259.0) (2026-10-15)


### Features

* **deviceconfig:** back up configurations over NETCONF ([#3438](https://github.com/MustardSeedNetworks/seed/issues/3438)) ([789185f](https://github.com/MustardSeedNetworks/seed/commit/789185f4cf6c0ad2663cc477148d3e5e12ee5da8))
* **deviceconfig:** diff stored configurations and alert on change (P-D2) ([#3445](https://github.com/MustardSeedNetworks/seed/issues/3445)) ([f978ac7](https://github.com/MustardSeedNetworks/seed/commit/f978ac747285871afc7910c279360665944bc80c)), closes [#3444](https://github.com/MustardSeedNetworks/seed/issues/3444)
* **ipam:** DHCP scope utilization and exhaustion alert (P-D5) ([#3447](https://github.com/MustardSeedNetworks/seed/issues/3447)) ([14be3fc](https://github.com/MustardSeedNetworks/seed/commit/14be3fc1131e2d70ce1390a8ccea0a672dcf4054))
* **ipam:** report subnet address utilization ([#3441](https://github.com/MustardSeedNetworks/seed/issues/3441)) ([0d9a9a7](https://github.com/MustardSeedNetworks/seed/commit/0d9a9a7ce8e725b56be5a3aaa810d21d1ad1edea))


### Bug Fixes

* **deps:** update dependency lucide-react to v1.53.0 ([#3446](https://github.com/MustardSeedNetworks/seed/issues/3446)) ([55ee73a](https://github.com/MustardSeedNetworks/seed/commit/55ee73ad9d5a8f3af52f4e084f2ca5984b6837b9))


### Miscellaneous

* **deps:** update actions/setup-node action to v7.1.0 ([#3442](https://github.com/MustardSeedNetworks/seed/issues/3442)) ([84bc005](https://github.com/MustardSeedNetworks/seed/commit/84bc005ca8f3c6578cc8768186abf00815f94318))

## [0.258.0](https://github.com/MustardSeedNetworks/seed/compare/v0.257.8...v0.258.0) (2026-10-15)


### Features

* **deviceconfig:** back up switch configurations over SSH ([#3122](https://github.com/MustardSeedNetworks/seed/issues/3122)) ([8071bfd](https://github.com/MustardSeedNetworks/seed/commit/8071bfd20f8c11c57d81bb986be36303b4a58a77))
* **tftp:** serve files to devices from an admin-started TFTP session ([#3125](https://github.com/MustardSeedNetworks/seed/issues/3125)) ([dd9c9c8](https://github.com/MustardSeedNetworks/seed/commit/dd9c9c86ce1f6113ef073dbdb2625bde22daf935))


### Bug Fixes

* **topology:** read link utilization from the interface rates ([#3432](https://github.com/MustardSeedNetworks/seed/issues/3432)) ([b70c190](https://github.com/MustardSeedNetworks/seed/commit/b70c1901dadcfb5182dfe98142383e1c96987c75)), closes [#3024](https://github.com/MustardSeedNetworks/seed/issues/3024)
* **ui:** draw disabled controls with their own tokens, not opacity ([#3435](https://github.com/MustardSeedNetworks/seed/issues/3435)) ([ab90c93](https://github.com/MustardSeedNetworks/seed/commit/ab90c93328804814718e92129c204d36cf945cc3)), closes [#1944](https://github.com/MustardSeedNetworks/seed/issues/1944)


### Tests

* **e2e:** build the CI daemon with capture so the capture spec runs ([#3437](https://github.com/MustardSeedNetworks/seed/issues/3437)) ([6592187](https://github.com/MustardSeedNetworks/seed/commit/65921874b1ffffd6e1dee33eb94122e2591ef816))


### Continuous Integration

* **e2e:** run WebKit in the Playwright 1.64 image again ([#3430](https://github.com/MustardSeedNetworks/seed/issues/3430)) ([69dcecd](https://github.com/MustardSeedNetworks/seed/commit/69dcecd7a26b5971e5723bdaaa168fa671f37898)), closes [#2930](https://github.com/MustardSeedNetworks/seed/issues/2930)


### Miscellaneous

* **deps:** lock file maintenance ([#3431](https://github.com/MustardSeedNetworks/seed/issues/3431)) ([097168d](https://github.com/MustardSeedNetworks/seed/commit/097168d0871d40fe2c5ddd2734128e2b942a598b))
* **deps:** lock file maintenance ([#3433](https://github.com/MustardSeedNetworks/seed/issues/3433)) ([29aa993](https://github.com/MustardSeedNetworks/seed/commit/29aa9932af004b140d04814bb38990fffb1907d2))

## [0.257.8](https://github.com/MustardSeedNetworks/seed/compare/v0.257.7...v0.257.8) (2026-10-14)


### Miscellaneous

* **deps:** lock file maintenance ([#3428](https://github.com/MustardSeedNetworks/seed/issues/3428)) ([3b610de](https://github.com/MustardSeedNetworks/seed/commit/3b610deaccf46f1c0f7acd4827f8aa14954a9d12))

## [0.257.7](https://github.com/MustardSeedNetworks/seed/compare/v0.257.6...v0.257.7) (2026-10-14)


### Bug Fixes

* **guestaudit:** wait the full ping budget on macOS and Linux ([#3425](https://github.com/MustardSeedNetworks/seed/issues/3425)) ([425c803](https://github.com/MustardSeedNetworks/seed/commit/425c8031c452544d819bad524489a097622d8922)), closes [#3310](https://github.com/MustardSeedNetworks/seed/issues/3310)
* **reporting:** stop scheduled reports when the licence lacks the feature ([#3427](https://github.com/MustardSeedNetworks/seed/issues/3427)) ([ca910dc](https://github.com/MustardSeedNetworks/seed/commit/ca910dcabdf6c9340559a0370d4f71bed685cb0e)), closes [#3050](https://github.com/MustardSeedNetworks/seed/issues/3050)

## [0.257.6](https://github.com/MustardSeedNetworks/seed/compare/v0.257.5...v0.257.6) (2026-10-14)


### Bug Fixes

* **polling:** record nothing for a poll that Stop cancels ([#3421](https://github.com/MustardSeedNetworks/seed/issues/3421)) ([da48d75](https://github.com/MustardSeedNetworks/seed/commit/da48d75738e02c696a78ceec670f06c5eda93778)), closes [#3204](https://github.com/MustardSeedNetworks/seed/issues/3204)


### Tests

* **reporting:** wait for the capacity report to finish, not a deadline ([#3423](https://github.com/MustardSeedNetworks/seed/issues/3423)) ([7b128c6](https://github.com/MustardSeedNetworks/seed/commit/7b128c623861ba2b0fd47680165d90acf6d34c32)), closes [#3110](https://github.com/MustardSeedNetworks/seed/issues/3110)


### Miscellaneous

* **deps:** lock file maintenance ([#3424](https://github.com/MustardSeedNetworks/seed/issues/3424)) ([22f8471](https://github.com/MustardSeedNetworks/seed/commit/22f84716069550ec3f8e2523b499d7e4a34347ce))

## [0.257.5](https://github.com/MustardSeedNetworks/seed/compare/v0.257.4...v0.257.5) (2026-10-14)


### Bug Fixes

* **api:** give vulnerability settings one camelCase body for GET and PUT ([#3408](https://github.com/MustardSeedNetworks/seed/issues/3408)) ([1ddcf20](https://github.com/MustardSeedNetworks/seed/commit/1ddcf20690af13ad027573dee6557ceb8afbab94)), closes [#2971](https://github.com/MustardSeedNetworks/seed/issues/2971)
* **api:** keep the NVD API key on the server in vulnerability settings ([#3413](https://github.com/MustardSeedNetworks/seed/issues/3413)) ([45a504a](https://github.com/MustardSeedNetworks/seed/commit/45a504a2ca58fb5b3057d1a7d044f2ab499afd00)), closes [#3407](https://github.com/MustardSeedNetworks/seed/issues/3407)
* **ci:** scope the gitleaks scan to the history of HEAD ([#3416](https://github.com/MustardSeedNetworks/seed/issues/3416)) ([9de0dda](https://github.com/MustardSeedNetworks/seed/commit/9de0dda4942945e68a612381e802d7617f8157c6)), closes [#2991](https://github.com/MustardSeedNetworks/seed/issues/2991)
* **release:** keep the release a draft until goreleaser has filled it ([#3406](https://github.com/MustardSeedNetworks/seed/issues/3406)) ([ee6d036](https://github.com/MustardSeedNetworks/seed/commit/ee6d036d86b0f1e9a8d881b63dd29950a2fb3e65)), closes [#3157](https://github.com/MustardSeedNetworks/seed/issues/3157)
* **release:** link libpcap statically so the rpm runs on Fedora ([#3404](https://github.com/MustardSeedNetworks/seed/issues/3404)) ([7e5d411](https://github.com/MustardSeedNetworks/seed/commit/7e5d41165d770de2f7985d3aae2b3ba7ea19a56b)), closes [#2978](https://github.com/MustardSeedNetworks/seed/issues/2978)
* **retention:** purge raw SNMP observations and listener events ([#3419](https://github.com/MustardSeedNetworks/seed/issues/3419)) ([c206026](https://github.com/MustardSeedNetworks/seed/commit/c206026b1c114449d4a0eaf03d3891ba4b183675)), closes [#3009](https://github.com/MustardSeedNetworks/seed/issues/3009)
* **scheduler:** never poll or re-dispatch a job whose run is in flight ([#3402](https://github.com/MustardSeedNetworks/seed/issues/3402)) ([677083d](https://github.com/MustardSeedNetworks/seed/commit/677083d0171082cb232ae384d4920521a9e94c63)), closes [#3002](https://github.com/MustardSeedNetworks/seed/issues/3002)
* **vuln:** match a local CVE only to the versions it lists ([#3409](https://github.com/MustardSeedNetworks/seed/issues/3409)) ([3591b47](https://github.com/MustardSeedNetworks/seed/commit/3591b47c75ded751861f26a3dd79935f65f8dad7)), closes [#3061](https://github.com/MustardSeedNetworks/seed/issues/3061)


### Continuous Integration

* **lint:** replace the stem-copied C lint job with a bridge header format check ([#3418](https://github.com/MustardSeedNetworks/seed/issues/3418)) ([80ed46b](https://github.com/MustardSeedNetworks/seed/commit/80ed46bb435caa548e928c713280da1fceb57528)), closes [#3055](https://github.com/MustardSeedNetworks/seed/issues/3055)


### Miscellaneous

* **deps:** lock file maintenance ([#3405](https://github.com/MustardSeedNetworks/seed/issues/3405)) ([4cdfb25](https://github.com/MustardSeedNetworks/seed/commit/4cdfb2561f32b9354464fe5ccd9d8302dd259c9d))
* **deps:** lock file maintenance ([#3410](https://github.com/MustardSeedNetworks/seed/issues/3410)) ([dcb0951](https://github.com/MustardSeedNetworks/seed/commit/dcb09516f206bfaa0f9aa8f00e104b350b6bcc51))
* **deps:** lock file maintenance ([#3412](https://github.com/MustardSeedNetworks/seed/issues/3412)) ([9d6e9dc](https://github.com/MustardSeedNetworks/seed/commit/9d6e9dc11718dd463f0f786762e770168430444e))
* **deps:** lock file maintenance ([#3417](https://github.com/MustardSeedNetworks/seed/issues/3417)) ([e38947e](https://github.com/MustardSeedNetworks/seed/commit/e38947ed3b4bbd6d2a3b834cd84f9000bffd0304))
* **deps:** lock file maintenance ([#3420](https://github.com/MustardSeedNetworks/seed/issues/3420)) ([d1202f2](https://github.com/MustardSeedNetworks/seed/commit/d1202f26fe9c1b5fd049e81e54674caa4db0f198))
* **deps:** update actions/download-artifact action to v8.0.2 ([#3414](https://github.com/MustardSeedNetworks/seed/issues/3414)) ([4b43b52](https://github.com/MustardSeedNetworks/seed/commit/4b43b52d6df4d205a5dbd306659e5c61559d47a1))
* **deps:** update actions/upload-artifact action to v7.0.2 ([#3411](https://github.com/MustardSeedNetworks/seed/issues/3411)) ([4706618](https://github.com/MustardSeedNetworks/seed/commit/4706618ff0d1a746e935f0f1d088bd133f48c33d))
* **packaging:** delete the dead .nfpm.yaml and drop survey from the package description ([#3415](https://github.com/MustardSeedNetworks/seed/issues/3415)) ([410d9d1](https://github.com/MustardSeedNetworks/seed/commit/410d9d17f7572407e13623932a6655a359f9278d)), closes [#2980](https://github.com/MustardSeedNetworks/seed/issues/2980)

## [0.257.4](https://github.com/MustardSeedNetworks/seed/compare/v0.257.3...v0.257.4) (2026-10-14)


### Bug Fixes

* **gateway:** ping IPv6 gateways over ICMPv6, link-local ones with their zone ([#3400](https://github.com/MustardSeedNetworks/seed/issues/3400)) ([96d5afc](https://github.com/MustardSeedNetworks/seed/commit/96d5afc011e895137ef0d2f5ec21575a199164cd)), closes [#3251](https://github.com/MustardSeedNetworks/seed/issues/3251)
* **snmp:** send each v3 credential at its own security level ([#3398](https://github.com/MustardSeedNetworks/seed/issues/3398)) ([b4b081b](https://github.com/MustardSeedNetworks/seed/commit/b4b081b03442c62e04d7b8a7b8629e240fd247db)), closes [#3053](https://github.com/MustardSeedNetworks/seed/issues/3053)
* **sso:** keep the stored client secret when a provider is re-saved ([#3401](https://github.com/MustardSeedNetworks/seed/issues/3401)) ([642d0a6](https://github.com/MustardSeedNetworks/seed/commit/642d0a6d05dd0cf691e2d3c6e50fe339029fb38e)), closes [#3280](https://github.com/MustardSeedNetworks/seed/issues/3280)


### Miscellaneous

* **deps:** lock file maintenance ([#3395](https://github.com/MustardSeedNetworks/seed/issues/3395)) ([76ba193](https://github.com/MustardSeedNetworks/seed/commit/76ba19339535d5291a092c005471970f84e149ea))
* **deps:** lock file maintenance ([#3399](https://github.com/MustardSeedNetworks/seed/issues/3399)) ([7a99639](https://github.com/MustardSeedNetworks/seed/commit/7a996395b213bb2376702959445259bfd6a0284b))
* **deps:** update node.js to v26.11.1 ([#3397](https://github.com/MustardSeedNetworks/seed/issues/3397)) ([167e73b](https://github.com/MustardSeedNetworks/seed/commit/167e73b973214070290a6809859a44b55665dd7c))

## [0.257.3](https://github.com/MustardSeedNetworks/seed/compare/v0.257.2...v0.257.3) (2026-10-13)


### Bug Fixes

* **deps:** update module golang.org/x/sys to v0.49.0 ([#3394](https://github.com/MustardSeedNetworks/seed/issues/3394)) ([c9580b6](https://github.com/MustardSeedNetworks/seed/commit/c9580b6d01df20813ef5f70a3b26da29d3d555f2))
* **wifi:** feed the rogue-AP rule discovery's wired MACs ([#3390](https://github.com/MustardSeedNetworks/seed/issues/3390)) ([97a08a8](https://github.com/MustardSeedNetworks/seed/commit/97a08a89aadfce5da7c05ff6927e0a7d358d8ae8)), closes [#2882](https://github.com/MustardSeedNetworks/seed/issues/2882)
* **wifi:** scan the radio the request names, refuse a wired one ([#3393](https://github.com/MustardSeedNetworks/seed/issues/3393)) ([f3501f2](https://github.com/MustardSeedNetworks/seed/commit/f3501f217af95fd4d31246d857a48b06e0675e58)), closes [#2881](https://github.com/MustardSeedNetworks/seed/issues/2881)


### Miscellaneous

* **deps:** lock file maintenance ([#3391](https://github.com/MustardSeedNetworks/seed/issues/3391)) ([015c506](https://github.com/MustardSeedNetworks/seed/commit/015c5068f8706f141fab4816e50daacc5551d914))

## [0.257.2](https://github.com/MustardSeedNetworks/seed/compare/v0.257.1...v0.257.2) (2026-10-13)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.0.16 ([#3386](https://github.com/MustardSeedNetworks/seed/issues/3386)) ([e3a4f23](https://github.com/MustardSeedNetworks/seed/commit/e3a4f23042f7b69411676fecf5dcfb7ba061adbb))
* **e2e:** build the E2E backend with cgo on macOS ([#3385](https://github.com/MustardSeedNetworks/seed/issues/3385)) ([5b2240c](https://github.com/MustardSeedNetworks/seed/commit/5b2240cabace98c0edff5bbb871306922e030fa8)), closes [#2518](https://github.com/MustardSeedNetworks/seed/issues/2518)
* **netif:** identify darwin chipsets from the IORegistry ([#3388](https://github.com/MustardSeedNetworks/seed/issues/3388)) ([d65e20f](https://github.com/MustardSeedNetworks/seed/commit/d65e20feef17a3aaa3d189af86c0a3dda1b69a52))

## [0.257.1](https://github.com/MustardSeedNetworks/seed/compare/v0.257.0...v0.257.1) (2026-10-13)


### Bug Fixes

* **system:** measure CPU over the sampler's own window so darwin reads non-zero ([#3384](https://github.com/MustardSeedNetworks/seed/issues/3384)) ([7c72412](https://github.com/MustardSeedNetworks/seed/commit/7c724121c46814f1bc28629c0f271fe4b0030f3c)), closes [#2773](https://github.com/MustardSeedNetworks/seed/issues/2773)


### Miscellaneous

* **config:** delete the SystemConfig loader nothing calls ([#3382](https://github.com/MustardSeedNetworks/seed/issues/3382)) ([b150a59](https://github.com/MustardSeedNetworks/seed/commit/b150a59a6a3786cf8c599ab320e783f7a12d9f18)), closes [#3359](https://github.com/MustardSeedNetworks/seed/issues/3359)

## [0.257.0](https://github.com/MustardSeedNetworks/seed/compare/v0.256.0...v0.257.0) (2026-10-13)


### Features

* **polling:** test a target with one poll now and record its last success ([#3379](https://github.com/MustardSeedNetworks/seed/issues/3379)) ([979c3a2](https://github.com/MustardSeedNetworks/seed/commit/979c3a2386ac54ff6001cf7214e915488791e64a))


### Bug Fixes

* **ci:** run the storybook defect contract on its own story file ([#3381](https://github.com/MustardSeedNetworks/seed/issues/3381)) ([d95b14e](https://github.com/MustardSeedNetworks/seed/commit/d95b14e5a5a6f4cda49cf8fb5ca6142621aab302))

## [0.256.0](https://github.com/MustardSeedNetworks/seed/compare/v0.255.3...v0.256.0) (2026-10-13)


### Features

* **ui:** pick the polling target's credential from the vault ([#3374](https://github.com/MustardSeedNetworks/seed/issues/3374)) ([29bc7a0](https://github.com/MustardSeedNetworks/seed/commit/29bc7a0646291005693c7d8e648c1c932f2f2729))


### Bug Fixes

* **topology:** judge node freshness against its poll interval ([#3375](https://github.com/MustardSeedNetworks/seed/issues/3375)) ([bcafc4c](https://github.com/MustardSeedNetworks/seed/commit/bcafc4c8f0b110c9bfb29b2a2807bca6403b0fff))
* **ui:** put the polling-target form in the shared Modal ([#3377](https://github.com/MustardSeedNetworks/seed/issues/3377)) ([da2f797](https://github.com/MustardSeedNetworks/seed/commit/da2f7979260e65aa0a1a57288847032f417ca70a)), closes [#2524](https://github.com/MustardSeedNetworks/seed/issues/2524)

## [0.255.3](https://github.com/MustardSeedNetworks/seed/compare/v0.255.2...v0.255.3) (2026-10-13)


### Bug Fixes

* **build:** make local lint and E2E cleanup match CI on Linux ([#3370](https://github.com/MustardSeedNetworks/seed/issues/3370)) ([4353e33](https://github.com/MustardSeedNetworks/seed/commit/4353e33deba40f461a921cb1fca51e48d5159521)), closes [#2730](https://github.com/MustardSeedNetworks/seed/issues/2730) [#2826](https://github.com/MustardSeedNetworks/seed/issues/2826)


### Code Refactoring

* **enumerate:** split the BLE scan into stages ([#3372](https://github.com/MustardSeedNetworks/seed/issues/3372)) ([20a3b82](https://github.com/MustardSeedNetworks/seed/commit/20a3b824c20fd872c34bd094c5913a68e9abb1b6))


### Miscellaneous

* **deps:** lock file maintenance ([#3373](https://github.com/MustardSeedNetworks/seed/issues/3373)) ([34127ea](https://github.com/MustardSeedNetworks/seed/commit/34127eaa4aa5bdc8a0b262e3f6cc0d78c6337e93))

## [0.255.2](https://github.com/MustardSeedNetworks/seed/compare/v0.255.1...v0.255.2) (2026-10-13)


### Bug Fixes

* **discovery:** name an on-link learned host route without a dangling "via" ([#3363](https://github.com/MustardSeedNetworks/seed/issues/3363)) ([aa679e4](https://github.com/MustardSeedNetworks/seed/commit/aa679e4e285d90c49d6e03affbd92092bb7a1c30)), closes [#2827](https://github.com/MustardSeedNetworks/seed/issues/2827)


### Continuous Integration

* block orphaned UI modules on every PR ([#3367](https://github.com/MustardSeedNetworks/seed/issues/3367)) ([9877660](https://github.com/MustardSeedNetworks/seed/commit/9877660f9f2b61c8505c0651cfd302a7888ac59a)), closes [#2707](https://github.com/MustardSeedNetworks/seed/issues/2707)
* gate the whole GOOS=windows tree on every event ([#3365](https://github.com/MustardSeedNetworks/seed/issues/3365)) ([265d80f](https://github.com/MustardSeedNetworks/seed/commit/265d80ffe5be6615cbacfa3cf21fbb5cc6a94249)), closes [#2291](https://github.com/MustardSeedNetworks/seed/issues/2291)


### Miscellaneous

* **deps:** lock file maintenance ([#3369](https://github.com/MustardSeedNetworks/seed/issues/3369)) ([9d8b16c](https://github.com/MustardSeedNetworks/seed/commit/9d8b16c4dfb243b914d9f66481eef764887a3c05))
* **deps:** update dependency js-yaml to v5.4.3 ([#3368](https://github.com/MustardSeedNetworks/seed/issues/3368)) ([c57f165](https://github.com/MustardSeedNetworks/seed/commit/c57f1650114def9b54fccd3a0579b5e378336b2b))
* **deps:** update dependency nanoid to v6.0.2 ([#3366](https://github.com/MustardSeedNetworks/seed/issues/3366)) ([054e418](https://github.com/MustardSeedNetworks/seed/commit/054e418c2c76e84e71385155a375ca0ff9ad6fc3))

## [0.255.1](https://github.com/MustardSeedNetworks/seed/compare/v0.255.0...v0.255.1) (2026-10-12)


### Bug Fixes

* **config:** drop the database tuning keys the daemon never read ([#3360](https://github.com/MustardSeedNetworks/seed/issues/3360)) ([57286d5](https://github.com/MustardSeedNetworks/seed/commit/57286d5bf3ad3930c687813a07602b615ee8912f)), closes [#2570](https://github.com/MustardSeedNetworks/seed/issues/2570)
* **discovery:** read mDNS names whose labels contain a dot (D-SEED-61) ([#3353](https://github.com/MustardSeedNetworks/seed/issues/3353)) ([59b3a3e](https://github.com/MustardSeedNetworks/seed/commit/59b3a3e9a4bbafff26bdf4d776463220153fbb8b)), closes [#2626](https://github.com/MustardSeedNetworks/seed/issues/2626)
* **gateway:** report a missing default route as ErrNoGateway ([#3362](https://github.com/MustardSeedNetworks/seed/issues/3362)) ([5d3aedf](https://github.com/MustardSeedNetworks/seed/commit/5d3aedf56c5424b1c7e2f842a11291a640bf3ae9)), closes [#2375](https://github.com/MustardSeedNetworks/seed/issues/2375)


### Miscellaneous

* **deps:** lock file maintenance ([#3355](https://github.com/MustardSeedNetworks/seed/issues/3355)) ([2180da2](https://github.com/MustardSeedNetworks/seed/commit/2180da2c193721455981eb653a137a9e58e74df2))
* **deps:** lock file maintenance ([#3358](https://github.com/MustardSeedNetworks/seed/issues/3358)) ([afe3b26](https://github.com/MustardSeedNetworks/seed/commit/afe3b2679f5ab6fb75bb4019165412a6164c8dba))
* **deps:** lock file maintenance ([#3361](https://github.com/MustardSeedNetworks/seed/issues/3361)) ([d13f99f](https://github.com/MustardSeedNetworks/seed/commit/d13f99f73254f50265a0d3662baf1d809ebd2808))

## [0.255.0](https://github.com/MustardSeedNetworks/seed/compare/v0.254.5...v0.255.0) (2026-10-12)


### Features

* **reports:** move schedules to /report-schedules and route reports by id (S6-4 slice 46) ([#3350](https://github.com/MustardSeedNetworks/seed/issues/3350)) ([b144b33](https://github.com/MustardSeedNetworks/seed/commit/b144b336e6236256ef5d700328e679f92837c1f9))


### Bug Fixes

* **discovery:** report how much of each network a sweep covered ([#3352](https://github.com/MustardSeedNetworks/seed/issues/3352)) ([0f56f92](https://github.com/MustardSeedNetworks/seed/commit/0f56f92d732f28ddd21c1bdd53905394692b1565))
* **discovery:** write engine event frames from the stream handler only, and document the streams (S6-4 slice 45) ([#3349](https://github.com/MustardSeedNetworks/seed/issues/3349)) ([a04c545](https://github.com/MustardSeedNetworks/seed/commit/a04c54563870c5431bda528f6caef4e7fccb0dc6))
* **iperf:** wait for iperf3's own listening line, and stop killing the server at 10 s ([#3344](https://github.com/MustardSeedNetworks/seed/issues/3344)) ([cb090ad](https://github.com/MustardSeedNetworks/seed/commit/cb090ad3c75e0212f1a0c928756f656681220338)), closes [#3342](https://github.com/MustardSeedNetworks/seed/issues/3342) [#3343](https://github.com/MustardSeedNetworks/seed/issues/3343)
* **settings:** save every probe endpoint list back (S6-4 slice 40) ([#3336](https://github.com/MustardSeedNetworks/seed/issues/3336)) ([42da449](https://github.com/MustardSeedNetworks/seed/commit/42da449ba8cb57daecfe76ff12f94998455287c1))
* **sso:** send the handshake cookies to the callback, and document the handshake (S6-4 slice 44) ([#3346](https://github.com/MustardSeedNetworks/seed/issues/3346)) ([0a53efc](https://github.com/MustardSeedNetworks/seed/commit/0a53efccfc8f2c5af9696c5f97f20d804c53ad00))


### Code Refactoring

* **api:** type the diagnostic export document (S6-4 slice 43) ([#3345](https://github.com/MustardSeedNetworks/seed/issues/3345)) ([662d6bd](https://github.com/MustardSeedNetworks/seed/commit/662d6bdc1dd144c9550246f1fa81d8869ad8d64b))
* **api:** type the iperf client and server answers (S6-4 slice 39) ([#3334](https://github.com/MustardSeedNetworks/seed/issues/3334)) ([1db0db5](https://github.com/MustardSeedNetworks/seed/commit/1db0db5352e3be8679d5995a03176fefbf730501))
* **api:** type the passkey ceremony options (S6-4 slice 42) ([#3339](https://github.com/MustardSeedNetworks/seed/issues/3339)) ([33706f1](https://github.com/MustardSeedNetworks/seed/commit/33706f17b559f13ad64cde34c9ef85451d0ff7f0))
* **api:** type the setup and client-log answers (S6-4 slice 41) ([#3337](https://github.com/MustardSeedNetworks/seed/issues/3337)) ([8b8228f](https://github.com/MustardSeedNetworks/seed/commit/8b8228ff1e3a67e30f7f5c80b77062a7fd70313c))


### Miscellaneous

* **deps:** lock file maintenance ([#3338](https://github.com/MustardSeedNetworks/seed/issues/3338)) ([2337a39](https://github.com/MustardSeedNetworks/seed/commit/2337a39c15c46eac7a6ac1ee71f280b61034fa37))
* **deps:** lock file maintenance ([#3347](https://github.com/MustardSeedNetworks/seed/issues/3347)) ([d06a19a](https://github.com/MustardSeedNetworks/seed/commit/d06a19a411cda0b32edd49b60f3b3536049dc7f7))
* **deps:** lock file maintenance ([#3351](https://github.com/MustardSeedNetworks/seed/issues/3351)) ([1cadde9](https://github.com/MustardSeedNetworks/seed/commit/1cadde9d676857d7b828de7be16c9a7a3ab9a395))
* **deps:** update dependency @vitejs/plugin-react to v6.1.2 ([#3340](https://github.com/MustardSeedNetworks/seed/issues/3340)) ([de151cf](https://github.com/MustardSeedNetworks/seed/commit/de151cf64fbb9eec224c4d7720ebe1a42fcdc82e))
* **deps:** update dependency postcss to v8.5.29 ([#3341](https://github.com/MustardSeedNetworks/seed/issues/3341)) ([dfe2539](https://github.com/MustardSeedNetworks/seed/commit/dfe253908b5413b681973298c627ed272a0ed0b8))

## [0.254.5](https://github.com/MustardSeedNetworks/seed/compare/v0.254.4...v0.254.5) (2026-10-12)


### Code Refactoring

* **api:** type the MTU and traceroute answers (S6-4 slice 38) ([#3333](https://github.com/MustardSeedNetworks/seed/issues/3333)) ([ef4680c](https://github.com/MustardSeedNetworks/seed/commit/ef4680ca1ebc43593a6f56069ef61a39a4d1d044))
* **api:** type the port scan answer (S6-4 slice 36) ([#3329](https://github.com/MustardSeedNetworks/seed/issues/3329)) ([e3f90ac](https://github.com/MustardSeedNetworks/seed/commit/e3f90acfb75918987748790b5cb3c3bda7fdd374))
* **api:** type the settings answer (S6-4 slice 37) ([#3331](https://github.com/MustardSeedNetworks/seed/issues/3331)) ([3474ea3](https://github.com/MustardSeedNetworks/seed/commit/3474ea3d0ac7f8f51579a9cda07df64408af1226))


### Miscellaneous

* **deps:** lock file maintenance ([#3332](https://github.com/MustardSeedNetworks/seed/issues/3332)) ([a8a68af](https://github.com/MustardSeedNetworks/seed/commit/a8a68afa0a4ae0093354e81f38645dd7474b4a9e))

## [0.254.4](https://github.com/MustardSeedNetworks/seed/compare/v0.254.3...v0.254.4) (2026-10-12)


### Code Refactoring

* **api:** type the speed test start and fingerprint bodies (S6-4 slice 34) ([#3326](https://github.com/MustardSeedNetworks/seed/issues/3326)) ([1d35e16](https://github.com/MustardSeedNetworks/seed/commit/1d35e16d3e29dfbf48836475a5caae4e8a0213c5))
* **api:** type the Wi-Fi channel graph answer (S6-4 slice 35) ([#3328](https://github.com/MustardSeedNetworks/seed/issues/3328)) ([f6d8788](https://github.com/MustardSeedNetworks/seed/commit/f6d8788a07b80b765f5063005c902a9a8d49aaa4))

## [0.254.3](https://github.com/MustardSeedNetworks/seed/compare/v0.254.2...v0.254.3) (2026-10-12)


### Code Refactoring

* **api:** route vuln finding actions and capture downloads by pattern (S6-4 slice 32) ([#3323](https://github.com/MustardSeedNetworks/seed/issues/3323)) ([25c90c0](https://github.com/MustardSeedNetworks/seed/commit/25c90c0b74442d07e1e48b563a547e2b75c6f02d))
* **api:** type the system health answer (S6-4 slice 33) ([#3325](https://github.com/MustardSeedNetworks/seed/issues/3325)) ([f415765](https://github.com/MustardSeedNetworks/seed/commit/f4157655db9c00f767dbc3496814ba6f97465c69))

## [0.254.2](https://github.com/MustardSeedNetworks/seed/compare/v0.254.1...v0.254.2) (2026-10-11)


### Code Refactoring

* **api:** route alert actions by pattern with typed bodies (S6-4 slice 31) ([#3321](https://github.com/MustardSeedNetworks/seed/issues/3321)) ([ae8bce4](https://github.com/MustardSeedNetworks/seed/commit/ae8bce46129f40ebd4e3e460d795809ea21b3e31))
* **api:** route probe, topology node and engine device ids by pattern (S6-4 slice 30) ([#3320](https://github.com/MustardSeedNetworks/seed/issues/3320)) ([854b2d1](https://github.com/MustardSeedNetworks/seed/commit/854b2d10388e061fd124081fa45aaed8fc90c7fa))

## [0.254.1](https://github.com/MustardSeedNetworks/seed/compare/v0.254.0...v0.254.1) (2026-10-11)


### Code Refactoring

* **api:** route job, token and user ids by pattern (S6-4 slice 29) ([#3319](https://github.com/MustardSeedNetworks/seed/issues/3319)) ([6a9224d](https://github.com/MustardSeedNetworks/seed/commit/6a9224d71d457c2f37ee4d1ab3df14904e69a63c))
* **api:** route polling-target, credential and alert-rule ids by pattern ([#3317](https://github.com/MustardSeedNetworks/seed/issues/3317)) ([4096fa1](https://github.com/MustardSeedNetworks/seed/commit/4096fa19b118c302bae9b33fc1a35b38bb3ff05c))

## [0.254.0](https://github.com/MustardSeedNetworks/seed/compare/v0.253.1...v0.254.0) (2026-10-11)


### Features

* **api:** document the interface selection bodies (S6-4 slice 27) ([#3314](https://github.com/MustardSeedNetworks/seed/issues/3314)) ([a0f6010](https://github.com/MustardSeedNetworks/seed/commit/a0f6010faecb978b478e47062df2d3fc50f1a0f2))


### Miscellaneous

* **deps:** lock file maintenance ([#3315](https://github.com/MustardSeedNetworks/seed/issues/3315)) ([302612b](https://github.com/MustardSeedNetworks/seed/commit/302612b68f50259d48f1f7e3f3364c39863bb066))

## [0.253.1](https://github.com/MustardSeedNetworks/seed/compare/v0.253.0...v0.253.1) (2026-10-11)


### Bug Fixes

* **api:** give each profile-by-id shape its own route and document it ([#3313](https://github.com/MustardSeedNetworks/seed/issues/3313)) ([95f90a7](https://github.com/MustardSeedNetworks/seed/commit/95f90a75c12ac134f1a0eed84f01d23aed7dff16))
* **darwin:** bound helper start so a wedged fork cannot stall its caller ([#3311](https://github.com/MustardSeedNetworks/seed/issues/3311)) ([b7bb5e4](https://github.com/MustardSeedNetworks/seed/commit/b7bb5e4b48aaf7c480cfbf1471e59a79e8b5f01c))
* **dhcp:** read the macOS lease from the dynamic store, not ipconfig ([#3308](https://github.com/MustardSeedNetworks/seed/issues/3308)) ([c9dd9ed](https://github.com/MustardSeedNetworks/seed/commit/c9dd9ed74c6df8767cea70216008743dd5b45ab3))

## [0.253.0](https://github.com/MustardSeedNetworks/seed/compare/v0.252.0...v0.253.0) (2026-10-11)


### Features

* **api:** document the guest audit report and serve openPorts as a list ([#3299](https://github.com/MustardSeedNetworks/seed/issues/3299)) ([d10f429](https://github.com/MustardSeedNetworks/seed/commit/d10f429f378e4ba03b6c2be1b5cda11264fa8f56))


### Bug Fixes

* **api:** answer discovery service status with a documented DTO ([#3307](https://github.com/MustardSeedNetworks/seed/issues/3307)) ([6d5b97a](https://github.com/MustardSeedNetworks/seed/commit/6d5b97a3b3921de6d02626eb7a34fc64b23e825c))
* **api:** serve recent logs in camelCase and document both log reads ([#3305](https://github.com/MustardSeedNetworks/seed/issues/3305)) ([59a8736](https://github.com/MustardSeedNetworks/seed/commit/59a87362962d5420143d7282f9181b89097f37bd))
* **deps:** update dependency lucide-react to v1.52.0 ([#3300](https://github.com/MustardSeedNetworks/seed/issues/3300)) ([7aa8c59](https://github.com/MustardSeedNetworks/seed/commit/7aa8c59b3b1e20aae9b4d5996157854d2956c7f9))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.7.4 ([#3302](https://github.com/MustardSeedNetworks/seed/issues/3302)) ([fbb1f2f](https://github.com/MustardSeedNetworks/seed/commit/fbb1f2fc0f1a1f3e8294a3e9df8f028368059de0))


### Miscellaneous

* **deps:** lock file maintenance ([#3301](https://github.com/MustardSeedNetworks/seed/issues/3301)) ([05eee80](https://github.com/MustardSeedNetworks/seed/commit/05eee80d51751bc2ab68e1eb246939f55fa73a92))
* **deps:** lock file maintenance ([#3304](https://github.com/MustardSeedNetworks/seed/issues/3304)) ([bc21745](https://github.com/MustardSeedNetworks/seed/commit/bc217453403a70f53c37f7a113973e639daf4cba))
* **deps:** update dependency jsdom to v30.1.2 ([#3306](https://github.com/MustardSeedNetworks/seed/issues/3306)) ([3c99704](https://github.com/MustardSeedNetworks/seed/commit/3c99704a78b82138adc71ec44b826033119957b8))

## [0.252.0](https://github.com/MustardSeedNetworks/seed/compare/v0.251.0...v0.252.0) (2026-10-11)


### Features

* **api:** document the profile switch body and make the active profile read only ([#3298](https://github.com/MustardSeedNetworks/seed/issues/3298)) ([40185c5](https://github.com/MustardSeedNetworks/seed/commit/40185c5a121ec04566096e2fac270f91f8fed38d))


### Bug Fixes

* **api:** declare only the methods four more routes serve ([#3296](https://github.com/MustardSeedNetworks/seed/issues/3296)) ([2439e89](https://github.com/MustardSeedNetworks/seed/commit/2439e893aafad9e122f5a416e6dfd8f98a83bb8d))

## [0.251.0](https://github.com/MustardSeedNetworks/seed/compare/v0.250.0...v0.251.0) (2026-10-11)


### Features

* **api:** document the VLAN sub-interface bodies and serve its delete ([#3292](https://github.com/MustardSeedNetworks/seed/issues/3292)) ([173c0b3](https://github.com/MustardSeedNetworks/seed/commit/173c0b34ddd20d582a4cd4a02a07b80190e6687f))


### Bug Fixes

* **api:** declare only the methods the dns, wifi and profiles routes serve ([#3294](https://github.com/MustardSeedNetworks/seed/issues/3294)) ([c2e20b6](https://github.com/MustardSeedNetworks/seed/commit/c2e20b6f8face3816a96385c9d7f5b1f604ef789)), closes [#3261](https://github.com/MustardSeedNetworks/seed/issues/3261)
* **deps:** update module github.com/mustardseednetworks/foundation to v0.7.3 ([#3295](https://github.com/MustardSeedNetworks/seed/issues/3295)) ([c0a7bd9](https://github.com/MustardSeedNetworks/seed/commit/c0a7bd967fb5fd4aebdbe043b81dbff444a47e0f))

## [0.250.0](https://github.com/MustardSeedNetworks/seed/compare/v0.249.0...v0.250.0) (2026-10-11)


### Features

* **api:** document the DHCP lease request and response bodies ([#3289](https://github.com/MustardSeedNetworks/seed/issues/3289)) ([b0153d9](https://github.com/MustardSeedNetworks/seed/commit/b0153d91f74caae8a99c71b0a827873e9c333c21))
* **api:** document the discovered-devices list and scan bodies ([#3291](https://github.com/MustardSeedNetworks/seed/issues/3291)) ([16f7117](https://github.com/MustardSeedNetworks/seed/commit/16f711759b1d2afba41d8e4d87569d45a1079291))
* **api:** document the health-check run and probe anomaly bodies ([#3287](https://github.com/MustardSeedNetworks/seed/issues/3287)) ([8afb976](https://github.com/MustardSeedNetworks/seed/commit/8afb976a96e10202f90b36a2028f2ec1c3a80259))
* **api:** document the vulnerability status and public IP bodies ([#3286](https://github.com/MustardSeedNetworks/seed/issues/3286)) ([5154f0f](https://github.com/MustardSeedNetworks/seed/commit/5154f0fc59ce273c8088837997e22fa412a42a8d))


### Miscellaneous

* **deps:** update ubuntu:26.04 docker digest to f144425 ([#3290](https://github.com/MustardSeedNetworks/seed/issues/3290)) ([0a6a766](https://github.com/MustardSeedNetworks/seed/commit/0a6a766bd40a99a5bb5c39aea96f1bdf2550c305))

## [0.249.0](https://github.com/MustardSeedNetworks/seed/compare/v0.248.0...v0.249.0) (2026-10-10)


### Features

* **api:** document the settings defaults response ([#3284](https://github.com/MustardSeedNetworks/seed/issues/3284)) ([ee0f888](https://github.com/MustardSeedNetworks/seed/commit/ee0f8889be23a2db4be755c5d74f3292d0f0838b))


### Bug Fixes

* **dns:** read macOS scoped resolvers in process, not from scutil ([#3282](https://github.com/MustardSeedNetworks/seed/issues/3282)) ([ad2fce1](https://github.com/MustardSeedNetworks/seed/commit/ad2fce1f9e6034849acd9aaef1f133ae0ea9e762))

## [0.248.0](https://github.com/MustardSeedNetworks/seed/compare/v0.247.0...v0.248.0) (2026-10-10)


### Features

* **api:** document the settings write and alert test-send bodies ([#3281](https://github.com/MustardSeedNetworks/seed/issues/3281)) ([da13d4d](https://github.com/MustardSeedNetworks/seed/commit/da13d4d5fd599493388be0d2dbf944b0efa54d39))
* **api:** document the subnet, settings and DHCP renew acks ([#3278](https://github.com/MustardSeedNetworks/seed/issues/3278)) ([4c54adc](https://github.com/MustardSeedNetworks/seed/commit/4c54adcbd15c2f8f4c956ad68cfa6d120ceb860a))

## [0.247.0](https://github.com/MustardSeedNetworks/seed/compare/v0.246.0...v0.247.0) (2026-10-10)


### Features

* **api:** document the version and discovery status bodies ([#3275](https://github.com/MustardSeedNetworks/seed/issues/3275)) ([37763eb](https://github.com/MustardSeedNetworks/seed/commit/37763eb7b479159221a437845af3135b003f9a9c))
* **api:** document the Wi-Fi radio bodies ([#3277](https://github.com/MustardSeedNetworks/seed/issues/3277)) ([0a6546c](https://github.com/MustardSeedNetworks/seed/commit/0a6546ce16607c6d9947ffce812f98ed12bc12e3))

## [0.246.0](https://github.com/MustardSeedNetworks/seed/compare/v0.245.0...v0.246.0) (2026-10-10)


### Features

* **api:** document the alert-rule bodies ([#3272](https://github.com/MustardSeedNetworks/seed/issues/3272)) ([0df68a3](https://github.com/MustardSeedNetworks/seed/commit/0df68a365764e8f7abd3708ce4c6ccf8556ef0f5))
* **api:** document the flow signature and indicator bodies ([#3274](https://github.com/MustardSeedNetworks/seed/issues/3274)) ([4a64481](https://github.com/MustardSeedNetworks/seed/commit/4a64481ef24da1207e09a64f25d01222e585bd1f))
* **api:** document the topology read bodies ([#3271](https://github.com/MustardSeedNetworks/seed/issues/3271)) ([10202a0](https://github.com/MustardSeedNetworks/seed/commit/10202a0393daa99916fa631771f1d18b93e34e04))

## [0.245.0](https://github.com/MustardSeedNetworks/seed/compare/v0.244.0...v0.245.0) (2026-10-10)


### Features

* **api:** document polling-target and device-credential bodies ([#3269](https://github.com/MustardSeedNetworks/seed/issues/3269)) ([6fc20b9](https://github.com/MustardSeedNetworks/seed/commit/6fc20b905151e43cece125129f865960f7ed0235))
* **api:** document request and response bodies for 8 more operations ([#3268](https://github.com/MustardSeedNetworks/seed/issues/3268)) ([5c4664d](https://github.com/MustardSeedNetworks/seed/commit/5c4664dbaa0ff62a6ab9f67125e3a35a022f0af4))

## [0.244.0](https://github.com/MustardSeedNetworks/seed/compare/v0.243.0...v0.244.0) (2026-10-10)


### Features

* **api:** document request and response bodies for 12 more operations ([#3267](https://github.com/MustardSeedNetworks/seed/issues/3267)) ([cb3c389](https://github.com/MustardSeedNetworks/seed/commit/cb3c389894c55e534b6f51e26a9fdde8e227c0d6))
* **api:** document request and response bodies for 15 more operations ([#3264](https://github.com/MustardSeedNetworks/seed/issues/3264)) ([9ddae12](https://github.com/MustardSeedNetworks/seed/commit/9ddae12ede8a6fc625e380485ed4af0e0e6adcfc))

## [0.243.0](https://github.com/MustardSeedNetworks/seed/compare/v0.242.0...v0.243.0) (2026-10-10)


### Features

* **api:** document request and response bodies for 33 more operations ([#3263](https://github.com/MustardSeedNetworks/seed/issues/3263)) ([ee9aa8d](https://github.com/MustardSeedNetworks/seed/commit/ee9aa8daf6536376cd95b499d96e27d636216768))
* **api:** publish the reflected DTO schemas in docs/openapi.yaml ([#3260](https://github.com/MustardSeedNetworks/seed/issues/3260)) ([f170ab5](https://github.com/MustardSeedNetworks/seed/commit/f170ab596b0610bd6db7ce7ad1988514b91c4dc2))

## [0.242.0](https://github.com/MustardSeedNetworks/seed/compare/v0.241.1...v0.242.0) (2026-10-10)


### Features

* **api:** generate docs/openapi.yaml from the route registry ([#3258](https://github.com/MustardSeedNetworks/seed/issues/3258)) ([73c56e3](https://github.com/MustardSeedNetworks/seed/commit/73c56e3bdc6d601dc6023c57a0ba556be9e8886b)), closes [#2752](https://github.com/MustardSeedNetworks/seed/issues/2752)


### Bug Fixes

* **deps:** move to Go 1.27.2 for the net/http HTTP/2 CVEs ([#3246](https://github.com/MustardSeedNetworks/seed/issues/3246)) ([1cae841](https://github.com/MustardSeedNetworks/seed/commit/1cae841d6242651183babbd9cc92b6ba95a71d88)), closes [#3245](https://github.com/MustardSeedNetworks/seed/issues/3245)
* **deps:** update dependency @tanstack/react-query to v5.104.1 ([#3240](https://github.com/MustardSeedNetworks/seed/issues/3240)) ([83cc043](https://github.com/MustardSeedNetworks/seed/commit/83cc0430b92ec70fffd588386fa78d6a0ed28513))
* **deps:** update dependency immer to v11.1.21 ([#3243](https://github.com/MustardSeedNetworks/seed/issues/3243)) ([482d93e](https://github.com/MustardSeedNetworks/seed/commit/482d93eae954bc14e9ec017755c29ecd44977d6e))
* **deps:** update dependency lucide-react to v1.50.0 ([#3242](https://github.com/MustardSeedNetworks/seed/issues/3242)) ([305941c](https://github.com/MustardSeedNetworks/seed/commit/305941c9c12aa2ad05a3996ac4f334e9e9799d34))
* **deps:** update dependency lucide-react to v1.51.0 ([#3257](https://github.com/MustardSeedNetworks/seed/issues/3257)) ([df9156e](https://github.com/MustardSeedNetworks/seed/commit/df9156e80ef84e950a12e536184286c562444c41))
* **deps:** update go dependencies ([#3241](https://github.com/MustardSeedNetworks/seed/issues/3241)) ([e4b1e72](https://github.com/MustardSeedNetworks/seed/commit/e4b1e727a8e3640c63f41cb8dd8c5be50d124bc8))
* **discovery:** wire the port-scan list and drop discovery settings nothing read ([#3244](https://github.com/MustardSeedNetworks/seed/issues/3244)) ([2044d9b](https://github.com/MustardSeedNetworks/seed/commit/2044d9b0205b305a2600fe6e616352164b96ce18)), closes [#2926](https://github.com/MustardSeedNetworks/seed/issues/2926)
* **gateway:** scope the lease router and IPv6 gateway to the selected interface ([#3252](https://github.com/MustardSeedNetworks/seed/issues/3252)) ([01c96d4](https://github.com/MustardSeedNetworks/seed/commit/01c96d4c96f1b1f702e1b8f2c2dadb84de2462a8)), closes [#2759](https://github.com/MustardSeedNetworks/seed/issues/2759)
* **topology:** name an LLDP near port from the agent's lldpLocPortTable ([#3259](https://github.com/MustardSeedNetworks/seed/issues/3259)) ([fca7bd0](https://github.com/MustardSeedNetworks/seed/commit/fca7bd0410abee1724522ccd66ad3d82f22d51e0)), closes [#2602](https://github.com/MustardSeedNetworks/seed/issues/2602)
* **ui:** dim colours instead of layers outside disabled states ([#3248](https://github.com/MustardSeedNetworks/seed/issues/3248)) ([91e6355](https://github.com/MustardSeedNetworks/seed/commit/91e63557ef5c26c1c28f1c2d2c608048b4d2fc91))


### Code Refactoring

* **api:** register every route through foundation's route registrar ([#3254](https://github.com/MustardSeedNetworks/seed/issues/3254)) ([fa446c2](https://github.com/MustardSeedNetworks/seed/commit/fa446c2fc607067c9ba343658925257994283fca))
* **identity:** persist MFA factors through an mfa.Store port ([#3237](https://github.com/MustardSeedNetworks/seed/issues/3237)) ([24cc840](https://github.com/MustardSeedNetworks/seed/commit/24cc84027b87b9be41f0609096072089a9cadc21))


### Tests

* **reporting:** let the capacity window end cross midnight UTC ([#3249](https://github.com/MustardSeedNetworks/seed/issues/3249)) ([655f0ae](https://github.com/MustardSeedNetworks/seed/commit/655f0aefce936ee777f71201b3ecc75581bd066a)), closes [#3247](https://github.com/MustardSeedNetworks/seed/issues/3247)


### Continuous Integration

* **niac:** run the routed NIAC E2E nightly against the latest release ([#3256](https://github.com/MustardSeedNetworks/seed/issues/3256)) ([db62d75](https://github.com/MustardSeedNetworks/seed/commit/db62d75219272f1d54dc9e68276d5cf019f5a907))


### Miscellaneous

* **deps:** lock file maintenance ([#3239](https://github.com/MustardSeedNetworks/seed/issues/3239)) ([206f5fa](https://github.com/MustardSeedNetworks/seed/commit/206f5fa22c992225a223690f6343d3f55a7169ef))
* **deps:** lock file maintenance ([#3250](https://github.com/MustardSeedNetworks/seed/issues/3250)) ([9497e6f](https://github.com/MustardSeedNetworks/seed/commit/9497e6f6ea8ab1d2dbff47e9822e8236d409d58e))

## [0.241.1](https://github.com/MustardSeedNetworks/seed/compare/v0.241.0...v0.241.1) (2026-10-08)


### Bug Fixes

* **theme:** paint native controls in the active theme's color scheme ([#3234](https://github.com/MustardSeedNetworks/seed/issues/3234)) ([3790fe6](https://github.com/MustardSeedNetworks/seed/commit/3790fe657fb3959caa64f695ae62d281dd93ff20)), closes [#3202](https://github.com/MustardSeedNetworks/seed/issues/3202)


### Code Refactoring

* **app:** build server.go's engine and use-case persistence in internal/app ([#3235](https://github.com/MustardSeedNetworks/seed/issues/3235)) ([556fb8a](https://github.com/MustardSeedNetworks/seed/commit/556fb8a21315b3a4411229bfa5ddb28b2bf15877))
* **app:** wire server_init.go's database services through internal/app ([#3233](https://github.com/MustardSeedNetworks/seed/issues/3233)) ([2e42f7d](https://github.com/MustardSeedNetworks/seed/commit/2e42f7dbb705956fbf0d09fd8a2e526dd9fb7a25))

## [0.241.0](https://github.com/MustardSeedNetworks/seed/compare/v0.240.0...v0.241.0) (2026-10-08)


### Features

* **ui:** add a per-user dashboard whose cards add, move and remove ([#3228](https://github.com/MustardSeedNetworks/seed/issues/3228)) ([4d8286e](https://github.com/MustardSeedNetworks/seed/commit/4d8286ec82a5d471ef3e5a3083268913f1115814))


### Code Refactoring

* **app:** apply the data-retention policy through app.RunDataRetention ([#3230](https://github.com/MustardSeedNetworks/seed/issues/3230)) ([733f71a](https://github.com/MustardSeedNetworks/seed/commit/733f71ab24e329b030981f4381e6f74c851818a8))
* **app:** build the passive-listener persistence in app.NewListenerPersistence ([#3232](https://github.com/MustardSeedNetworks/seed/issues/3232)) ([3bf3ad5](https://github.com/MustardSeedNetworks/seed/commit/3bf3ad57e4015ca905c72b7066d288ccc54cf96b))

## [0.240.0](https://github.com/MustardSeedNetworks/seed/compare/v0.239.0...v0.240.0) (2026-10-08)


### Features

* **multicast:** observe IGMP and MLD on a segment as a job ([#3220](https://github.com/MustardSeedNetworks/seed/issues/3220)) ([9cc8ba6](https://github.com/MustardSeedNetworks/seed/commit/9cc8ba603cadaa05cdd70cdd811f9ba204b54b80))
* **path:** add multi-path and path MTU cards to the path page ([#3221](https://github.com/MustardSeedNetworks/seed/issues/3221)) ([2e14170](https://github.com/MustardSeedNetworks/seed/commit/2e14170c7b32349d139bdbf5538532c2c827206c))
* **ui:** edit scheduled reports on the reports page ([#3216](https://github.com/MustardSeedNetworks/seed/issues/3216)) ([9c82f7e](https://github.com/MustardSeedNetworks/seed/commit/9c82f7ee1b9e27d75d5ec5d3db3dc728ccb2da5c))
* **ui:** flow explorer for top talkers, conversations and applications ([#3203](https://github.com/MustardSeedNetworks/seed/issues/3203)) ([25818a7](https://github.com/MustardSeedNetworks/seed/commit/25818a735ad8cf65fd0b908aa5b93de18c8e1132))


### Bug Fixes

* **deps:** update module github.com/shirou/gopsutil/v4 to v4.26.9 ([#3217](https://github.com/MustardSeedNetworks/seed/issues/3217)) ([1b11584](https://github.com/MustardSeedNetworks/seed/commit/1b11584dea721b98d1f876fe9b685741dc9bae87))
* **discovery:** keep a renumbered device's row and the rest of its flush ([#3215](https://github.com/MustardSeedNetworks/seed/issues/3215)) ([27a5893](https://github.com/MustardSeedNetworks/seed/commit/27a58931791c192b3756a67773e8c0936bc614ac)), closes [#3210](https://github.com/MustardSeedNetworks/seed/issues/3210)


### Code Refactoring

* **identity:** move the API token record into identity/tokens ([#3223](https://github.com/MustardSeedNetworks/seed/issues/3223)) ([50b37b7](https://github.com/MustardSeedNetworks/seed/commit/50b37b710213d382d0792de4017082fac157033c))
* **identity:** move the SSO sync input into identity/oauth ([#3225](https://github.com/MustardSeedNetworks/seed/issues/3225)) ([7c1b2e3](https://github.com/MustardSeedNetworks/seed/commit/7c1b2e3fa3b3c5de476582aa18c6140212011889))
* **identity:** move the user entity and its sentinels into identity/users ([#3219](https://github.com/MustardSeedNetworks/seed/issues/3219)) ([233431e](https://github.com/MustardSeedNetworks/seed/commit/233431e96c979e2a13ce513cfc182a3daa7f85a0))
* **identity:** move the WebAuthn credential into identity/mfa ([#3227](https://github.com/MustardSeedNetworks/seed/issues/3227)) ([8f46534](https://github.com/MustardSeedNetworks/seed/commit/8f4653422f98d255f7b27469cb31e081d792aa96))
* **identity:** route setup and recovery user writes through identityUsers ([#3229](https://github.com/MustardSeedNetworks/seed/issues/3229)) ([6ae122a](https://github.com/MustardSeedNetworks/seed/commit/6ae122a164e7a630d44f9652025531123a638ea1))


### Miscellaneous

* **deps:** lock file maintenance ([#3222](https://github.com/MustardSeedNetworks/seed/issues/3222)) ([798f658](https://github.com/MustardSeedNetworks/seed/commit/798f658e9907597146156ab304ff6745112a8d4e))
* **deps:** update dependency @chromatic-com/storybook to v5.4.0 ([#3226](https://github.com/MustardSeedNetworks/seed/issues/3226)) ([153c1d5](https://github.com/MustardSeedNetworks/seed/commit/153c1d54ca7efd856953e312dd03d044f09b79b1))

## [0.239.0](https://github.com/MustardSeedNetworks/seed/compare/v0.238.0...v0.239.0) (2026-10-08)


### Features

* **ui:** configure the alert email relay in settings ([#3211](https://github.com/MustardSeedNetworks/seed/issues/3211)) ([0402c0e](https://github.com/MustardSeedNetworks/seed/commit/0402c0e8ed154bd7efbc6e899163c8c1a6ae43a3))


### Code Refactoring

* **api:** move the log, device and vuln persistence writers to internal/app ([#3212](https://github.com/MustardSeedNetworks/seed/issues/3212)) ([f828573](https://github.com/MustardSeedNetworks/seed/commit/f8285738790b63eee8823ca531d341cd1598c474))

## [0.238.0](https://github.com/MustardSeedNetworks/seed/compare/v0.237.0...v0.238.0) (2026-10-08)


### Features

* **discovery:** run multi-path and path MTU discovery as jobs ([#3207](https://github.com/MustardSeedNetworks/seed/issues/3207)) ([d37f53b](https://github.com/MustardSeedNetworks/seed/commit/d37f53b878d26b27703982a5346016c0c6e033d1))
* **ui:** chart one interface's traffic and errors over a recent window ([#3206](https://github.com/MustardSeedNetworks/seed/issues/3206)) ([4fb67c4](https://github.com/MustardSeedNetworks/seed/commit/4fb67c408ef17ee3383f70b54399702ad80b209a)), closes [#3191](https://github.com/MustardSeedNetworks/seed/issues/3191)


### Code Refactoring

* **api:** hand the engine initialisers their store ports ([#3205](https://github.com/MustardSeedNetworks/seed/issues/3205)) ([bd0c1e6](https://github.com/MustardSeedNetworks/seed/commit/bd0c1e6d607f354a4e5130d3f7ec08e7c4d4de5d))

## [0.237.0](https://github.com/MustardSeedNetworks/seed/compare/v0.236.2...v0.237.0) (2026-10-08)


### Features

* **ui:** add the DSCP check card to the performance page ([#3181](https://github.com/MustardSeedNetworks/seed/issues/3181)) ([0025067](https://github.com/MustardSeedNetworks/seed/commit/00250674b94e6d922ec0e684444bfd83b70bd31c))
* **ui:** ask the operator about each learned network on the discovery card ([#3178](https://github.com/MustardSeedNetworks/seed/issues/3178)) ([d3e78fc](https://github.com/MustardSeedNetworks/seed/commit/d3e78fc9dba12afdf948b987c445439d1faab581))
* **ui:** edit alert escalation ladders in Settings ([#3188](https://github.com/MustardSeedNetworks/seed/issues/3188)) ([86eb4eb](https://github.com/MustardSeedNetworks/seed/commit/86eb4eb6d84f14bdc2626114496f9b6f617b5ba2))
* **ui:** list every polled interface sorted by error rate ([#3194](https://github.com/MustardSeedNetworks/seed/issues/3194)) ([008d928](https://github.com/MustardSeedNetworks/seed/commit/008d928fbd6609112f75d608ed6243ccf150aa5d))


### Bug Fixes

* **deps:** update dependency lucide-react to v1.49.0 ([#3176](https://github.com/MustardSeedNetworks/seed/issues/3176)) ([f0701ff](https://github.com/MustardSeedNetworks/seed/commit/f0701ffba2bf3cf9e8fce86066e542dd0ac7e199))
* **deps:** update dependency wouter to v3.12.0 ([#3177](https://github.com/MustardSeedNetworks/seed/issues/3177)) ([e164c4d](https://github.com/MustardSeedNetworks/seed/commit/e164c4d0047b41151706d79baa4562721606601a))
* **deps:** update dependency wouter to v3.13.0 ([#3195](https://github.com/MustardSeedNetworks/seed/issues/3195)) ([cbd3c3f](https://github.com/MustardSeedNetworks/seed/commit/cbd3c3f16cdfb42a9235ffe6e47ccc11d233887d))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.7.1 ([#3187](https://github.com/MustardSeedNetworks/seed/issues/3187)) ([d81e3ac](https://github.com/MustardSeedNetworks/seed/commit/d81e3ac0b0abcbb7557ffdacb0ec45e1ed0f247b))
* **deps:** update module modernc.org/sqlite to v1.60.1 ([#3174](https://github.com/MustardSeedNetworks/seed/issues/3174)) ([4cadd19](https://github.com/MustardSeedNetworks/seed/commit/4cadd19a2fea7a5745b1767026b179f90a9485d9))
* **discovery:** ask silent target-network addresses over SNMP ([#3201](https://github.com/MustardSeedNetworks/seed/issues/3201)) ([8dd3a9a](https://github.com/MustardSeedNetworks/seed/commit/8dd3a9a05c2bce9627f2f54aae0f167bf2b07962))
* **polling:** bound the routing collector's route-table walk ([#3193](https://github.com/MustardSeedNetworks/seed/issues/3193)) ([d470dc2](https://github.com/MustardSeedNetworks/seed/commit/d470dc2e4fbfd3e2557c8fe3ec3057a409f528e5)), closes [#2857](https://github.com/MustardSeedNetworks/seed/issues/2857)
* **topology:** give topology_nodes.primary_mac its producers ([#3197](https://github.com/MustardSeedNetworks/seed/issues/3197)) ([8d121fc](https://github.com/MustardSeedNetworks/seed/commit/8d121fce72a8ed9e04ff8fd9ec577e3f083d05e2)), closes [#2574](https://github.com/MustardSeedNetworks/seed/issues/2574)


### Code Refactoring

* **api:** move flow reads and the speed-test record behind app use-cases ([#3179](https://github.com/MustardSeedNetworks/seed/issues/3179)) ([5cbe6c5](https://github.com/MustardSeedNetworks/seed/commit/5cbe6c568e063dd3eb4c6808ba99cab743b5c880))
* **api:** move the durable job store behind an app use-case ([#3199](https://github.com/MustardSeedNetworks/seed/issues/3199)) ([6dfade8](https://github.com/MustardSeedNetworks/seed/commit/6dfade805b886546066619979588909522d6f4d8))


### Miscellaneous

* **deps:** lock file maintenance ([#3173](https://github.com/MustardSeedNetworks/seed/issues/3173)) ([5e5d496](https://github.com/MustardSeedNetworks/seed/commit/5e5d496097f7df55d72589afff116ed801851772))
* **deps:** lock file maintenance ([#3196](https://github.com/MustardSeedNetworks/seed/issues/3196)) ([4fe380e](https://github.com/MustardSeedNetworks/seed/commit/4fe380e18a68c65b7945db46de848bcec7354f38))
* **deps:** lock file maintenance ([#3198](https://github.com/MustardSeedNetworks/seed/issues/3198)) ([633917c](https://github.com/MustardSeedNetworks/seed/commit/633917ce191e27207482f622285a990a43fde768))
* **deps:** migrate the UI test stack to vitest 5 ([#3190](https://github.com/MustardSeedNetworks/seed/issues/3190)) ([13bdc96](https://github.com/MustardSeedNetworks/seed/commit/13bdc96bbc6522c50d660e0857580a49c69255e2)), closes [#3189](https://github.com/MustardSeedNetworks/seed/issues/3189)
* **deps:** update npm to v12.2.0 ([#3192](https://github.com/MustardSeedNetworks/seed/issues/3192)) ([4c06f17](https://github.com/MustardSeedNetworks/seed/commit/4c06f172f862882cfa89bc4422987d2856cf3797))
* **deps:** update storybook monorepo to v10.6.1 ([#3175](https://github.com/MustardSeedNetworks/seed/issues/3175)) ([159c991](https://github.com/MustardSeedNetworks/seed/commit/159c991bdaf8a436de93869c82fda559681eab6d))
* **lint:** enforce the inward direction from api, app and cmd ([#3184](https://github.com/MustardSeedNetworks/seed/issues/3184)) ([347dc2d](https://github.com/MustardSeedNetworks/seed/commit/347dc2d0c5d1c976e3872d1e3516112ac9be9f83)), closes [#3183](https://github.com/MustardSeedNetworks/seed/issues/3183)
* **make:** add validate-touched for targeted validation ([#3158](https://github.com/MustardSeedNetworks/seed/issues/3158)) ([6c67bc1](https://github.com/MustardSeedNetworks/seed/commit/6c67bc1ceaa2057b83593a417e495655d570ba25))

## [0.236.2](https://github.com/MustardSeedNetworks/seed/compare/v0.236.1...v0.236.2) (2026-10-05)


### Bug Fixes

* **deps:** update module modernc.org/sqlite to v1.60.0 ([#3170](https://github.com/MustardSeedNetworks/seed/issues/3170)) ([2882980](https://github.com/MustardSeedNetworks/seed/commit/2882980107fd01a8bce1e837f023a0f01ca2e48b))


### Miscellaneous

* **deps:** lock file maintenance ([#3171](https://github.com/MustardSeedNetworks/seed/issues/3171)) ([6f8262f](https://github.com/MustardSeedNetworks/seed/commit/6f8262fb5066e6e17c5c410510bff9d8bc5cd031))

## [0.236.1](https://github.com/MustardSeedNetworks/seed/compare/v0.236.0...v0.236.1) (2026-10-05)


### Miscellaneous

* **deps:** lock file maintenance ([#3166](https://github.com/MustardSeedNetworks/seed/issues/3166)) ([b7176be](https://github.com/MustardSeedNetworks/seed/commit/b7176be0044078cbbaafc3b723a762a8f9deedb9))
* **deps:** lock file maintenance ([#3169](https://github.com/MustardSeedNetworks/seed/issues/3169)) ([32cfeb1](https://github.com/MustardSeedNetworks/seed/commit/32cfeb18f2e74b2b1c1c8a0d38accf0e5a945c8b))

## [0.236.0](https://github.com/MustardSeedNetworks/seed/compare/v0.235.1...v0.236.0) (2026-10-05)


### Features

* **ui:** add a multicast listen card beside Bonjour on the network page ([#3165](https://github.com/MustardSeedNetworks/seed/issues/3165)) ([d4999f4](https://github.com/MustardSeedNetworks/seed/commit/d4999f42d65444a82f9bedd5e8e29e433b3fc84b))


### Bug Fixes

* **darwin:** stop the api tests forking iperf3 and networksetup ([#3160](https://github.com/MustardSeedNetworks/seed/issues/3160)) ([2e6b0a7](https://github.com/MustardSeedNetworks/seed/commit/2e6b0a759dfbd1c86938e537958b7a97e1e38169))
* **discovery:** read the macOS IPv6 neighbour cache without running ndp ([#3164](https://github.com/MustardSeedNetworks/seed/issues/3164)) ([3c51f7d](https://github.com/MustardSeedNetworks/seed/commit/3c51f7d6239f5e0422f1da1b4cff205b4c4ff7ce))


### Code Refactoring

* **ui:** let the compiler memoise DataTable and drop its memos ([#3159](https://github.com/MustardSeedNetworks/seed/issues/3159)) ([6ddb684](https://github.com/MustardSeedNetworks/seed/commit/6ddb6844413f1ecf4b75befb685687296fa4c3d0)), closes [#3066](https://github.com/MustardSeedNetworks/seed/issues/3066)


### Miscellaneous

* **deps:** lock file maintenance ([#3161](https://github.com/MustardSeedNetworks/seed/issues/3161)) ([63ed922](https://github.com/MustardSeedNetworks/seed/commit/63ed922403e839e19b9899800fc5290d76133f99))

## [0.235.1](https://github.com/MustardSeedNetworks/seed/compare/v0.235.0...v0.235.1) (2026-10-05)


### Bug Fixes

* **acceptance:** read NIAC's attachment pool as a list of switches ([#3149](https://github.com/MustardSeedNetworks/seed/issues/3149)) ([c0a019d](https://github.com/MustardSeedNetworks/seed/commit/c0a019d721e88bafeadae37db23329a35b14bd83)), closes [#3148](https://github.com/MustardSeedNetworks/seed/issues/3148)


### Code Refactoring

* **api:** move vulnerability triage behind an app use-case ([#3152](https://github.com/MustardSeedNetworks/seed/issues/3152)) ([c2ec5d1](https://github.com/MustardSeedNetworks/seed/commit/c2ec5d1a02c694770b04b39c68ba8d310bdca3d2))
* **ui:** drop the compiler-provided memos from the settings sections ([#3147](https://github.com/MustardSeedNetworks/seed/issues/3147)) ([0b3e32c](https://github.com/MustardSeedNetworks/seed/commit/0b3e32cb6334d37b6b7f682e9118cab7b148682b))
* **ui:** drop the last component memos the compiler provides ([#3151](https://github.com/MustardSeedNetworks/seed/issues/3151)) ([8748d62](https://github.com/MustardSeedNetworks/seed/commit/8748d62d8c4ed748c48ab73db64183759cdeccf1))
* **ui:** let the compiler memoize useNetworkDiscoveryAutoScan ([#3154](https://github.com/MustardSeedNetworks/seed/issues/3154)) ([f22a10e](https://github.com/MustardSeedNetworks/seed/commit/f22a10eec0423cc8b983202a68d88153460d2fd5))


### Miscellaneous

* **deps:** lock file maintenance ([#3156](https://github.com/MustardSeedNetworks/seed/issues/3156)) ([824a290](https://github.com/MustardSeedNetworks/seed/commit/824a290d6831e26225aa5ef7b8a7a80f322d0d54))

## [0.235.0](https://github.com/MustardSeedNetworks/seed/compare/v0.234.1...v0.235.0) (2026-10-05)


### Features

* **path:** add a continuous path monitor card beside the one-shot trace ([#3142](https://github.com/MustardSeedNetworks/seed/issues/3142)) ([bd57139](https://github.com/MustardSeedNetworks/seed/commit/bd57139e1878e92a9f79c711af0b6eba58773810))


### Bug Fixes

* **build:** compile components with defaulted props, drop their memos ([#3134](https://github.com/MustardSeedNetworks/seed/issues/3134)) ([3fb20cf](https://github.com/MustardSeedNetworks/seed/commit/3fb20cfc7d257ee0fac217b01719e5c5f2ebfa6c))
* **ci:** update a same-day OUI refresh branch in place instead of failing the push ([#3143](https://github.com/MustardSeedNetworks/seed/issues/3143)) ([247cf30](https://github.com/MustardSeedNetworks/seed/commit/247cf307005c21ed24b654a2824877e62bf2525a)), closes [#2366](https://github.com/MustardSeedNetworks/seed/issues/2366)


### Code Refactoring

* **api:** move alert delivery and outbox wiring into internal/app ([#3145](https://github.com/MustardSeedNetworks/seed/issues/3145)) ([983e976](https://github.com/MustardSeedNetworks/seed/commit/983e9763b367b366313235b554ebbccdc6b75967))
* **roles:** move the role names out of internal/database ([#3136](https://github.com/MustardSeedNetworks/seed/issues/3136)) ([9f1df93](https://github.com/MustardSeedNetworks/seed/commit/9f1df9360c9aa8ab1052ede716199d65b2b6da71))
* **ui:** drop FC&lt;&gt; component typing and guard against its return ([#3137](https://github.com/MustardSeedNetworks/seed/issues/3137)) ([07139d1](https://github.com/MustardSeedNetworks/seed/commit/07139d1217f3e79455dc42ee0362eb3429e03651)), closes [#3135](https://github.com/MustardSeedNetworks/seed/issues/3135)
* **ui:** drop the compiler-provided memos from the cards ([#3146](https://github.com/MustardSeedNetworks/seed/issues/3146)) ([88ff8a3](https://github.com/MustardSeedNetworks/seed/commit/88ff8a30e86180b844d30ee7af29d86c105cb384))


### Tests

* **reporting:** read summary PDF streams by their length ([#3140](https://github.com/MustardSeedNetworks/seed/issues/3140)) ([ba5bc6f](https://github.com/MustardSeedNetworks/seed/commit/ba5bc6fdbaf932f5b7542ddf4be1e39bcc340b8e)), closes [#3138](https://github.com/MustardSeedNetworks/seed/issues/3138)


### Continuous Integration

* **release:** skip release-please while the release PR is queued ([#3132](https://github.com/MustardSeedNetworks/seed/issues/3132)) ([4c68e9a](https://github.com/MustardSeedNetworks/seed/commit/4c68e9a4eb75e68b31ab67476e7daa4af202ec5b))


### Miscellaneous

* **deps:** lock file maintenance ([#3139](https://github.com/MustardSeedNetworks/seed/issues/3139)) ([8219daa](https://github.com/MustardSeedNetworks/seed/commit/8219daacc8f8f77dd4d823ce02c61d73a283708b))
* **deps:** lock file maintenance ([#3144](https://github.com/MustardSeedNetworks/seed/issues/3144)) ([46ea134](https://github.com/MustardSeedNetworks/seed/commit/46ea13464fb2d5f6daf45605b8d8f643a19930b5))

## [0.234.1](https://github.com/MustardSeedNetworks/seed/compare/v0.234.0...v0.234.1) (2026-10-05)


### Bug Fixes

* **ui:** save settings on an edit, not after a 500 ms window ([#3126](https://github.com/MustardSeedNetworks/seed/issues/3126)) ([77cd22f](https://github.com/MustardSeedNetworks/seed/commit/77cd22f7a89c9f38da639590bf48724d7417802d)), closes [#2994](https://github.com/MustardSeedNetworks/seed/issues/2994)


### Code Refactoring

* **history:** read probe and anomaly history through an app use-case ([#3128](https://github.com/MustardSeedNetworks/seed/issues/3128)) ([1763e0b](https://github.com/MustardSeedNetworks/seed/commit/1763e0b8beec8c896ff225c5f0abc708a63166a7))


### Continuous Integration

* run the macOS and Windows backend jobs only in the merge queue and on main ([#3130](https://github.com/MustardSeedNetworks/seed/issues/3130)) ([3623e8d](https://github.com/MustardSeedNetworks/seed/commit/3623e8dc46e046de8ac5c0d9d802be9bf41348a1)), closes [#3129](https://github.com/MustardSeedNetworks/seed/issues/3129)

## [0.234.0](https://github.com/MustardSeedNetworks/seed/compare/v0.233.0...v0.234.0) (2026-10-05)


### Features

* **ui:** packet capture card on the Network page ([#2988](https://github.com/MustardSeedNetworks/seed/issues/2988)) ([f9e0708](https://github.com/MustardSeedNetworks/seed/commit/f9e0708798d4ae2187a16c482addb0ea5d711fa6))
* **voip:** score RTP call quality with the E-model and alert on poor calls ([#3118](https://github.com/MustardSeedNetworks/seed/issues/3118)) ([8b6de0d](https://github.com/MustardSeedNetworks/seed/commit/8b6de0d90b9aca7de949e141b3280d41641551fc)), closes [#3117](https://github.com/MustardSeedNetworks/seed/issues/3117)


### Bug Fixes

* **ui:** keep keyboard focus on controls the discovery and log dialogs change ([#3119](https://github.com/MustardSeedNetworks/seed/issues/3119)) ([1f0048b](https://github.com/MustardSeedNetworks/seed/commit/1f0048baff2c6bf460b02a3adb82cee5ed3f2298)), closes [#2996](https://github.com/MustardSeedNetworks/seed/issues/2996)

## [0.233.0](https://github.com/MustardSeedNetworks/seed/compare/v0.232.1...v0.233.0) (2026-10-05)


### Features

* **discovery:** record the operator's decision on a learned network ([#3112](https://github.com/MustardSeedNetworks/seed/issues/3112)) ([cab452d](https://github.com/MustardSeedNetworks/seed/commit/cab452dd2a9fc52346464a7a7f49bc816633a19e))
* **flows:** alert on flows to operator-listed threat indicators ([#3109](https://github.com/MustardSeedNetworks/seed/issues/3109)) ([e5ea465](https://github.com/MustardSeedNetworks/seed/commit/e5ea465cb94c837226e1bb0824cd8296571e5f5f)), closes [#3106](https://github.com/MustardSeedNetworks/seed/issues/3106)
* **flows:** name the application of each collected flow ([#3103](https://github.com/MustardSeedNetworks/seed/issues/3103)) ([70cc970](https://github.com/MustardSeedNetworks/seed/commit/70cc97026a90e3acbab8bb5c960bbe0cad7e547d)), closes [#3101](https://github.com/MustardSeedNetworks/seed/issues/3101)
* **flows:** top talkers and conversations over collected flows ([#3099](https://github.com/MustardSeedNetworks/seed/issues/3099)) ([82d6400](https://github.com/MustardSeedNetworks/seed/commit/82d6400ba10056a1995285165f2a4a480c2f0278)), closes [#3095](https://github.com/MustardSeedNetworks/seed/issues/3095)
* **listener:** record microbursts from 1 ms capture bins ([#3111](https://github.com/MustardSeedNetworks/seed/issues/3111)) ([246692c](https://github.com/MustardSeedNetworks/seed/commit/246692cf539cbfee41a743a6d2d1476c9cf7629d))


### Bug Fixes

* **database:** drop the tables nothing writes ([#3116](https://github.com/MustardSeedNetworks/seed/issues/3116)) ([59e9f17](https://github.com/MustardSeedNetworks/seed/commit/59e9f17c4ac3c2ae7b40662a22bdda345816a1ec))
* **deps:** update dependency @tanstack/react-query to v5.104.0 ([#2976](https://github.com/MustardSeedNetworks/seed/issues/2976)) ([229fb23](https://github.com/MustardSeedNetworks/seed/commit/229fb23965ebf92d88447fbf64e6992fb5590eea))
* **deps:** update dependency react-hook-form to v7.89.0 ([#2983](https://github.com/MustardSeedNetworks/seed/issues/2983)) ([543213a](https://github.com/MustardSeedNetworks/seed/commit/543213af46cc9e31a04ea44a58c20de22a722628))
* **link:** read hasIP as the daemon sends it ([#3114](https://github.com/MustardSeedNetworks/seed/issues/3114)) ([14e14af](https://github.com/MustardSeedNetworks/seed/commit/14e14afd16b76c613691ad4bd4b7616827ae7221)), closes [#2696](https://github.com/MustardSeedNetworks/seed/issues/2696)
* **ui:** set up the focus trap before the dialog paints ([#3107](https://github.com/MustardSeedNetworks/seed/issues/3107)) ([315e452](https://github.com/MustardSeedNetworks/seed/commit/315e4521bb626908e11a0095709d42fc4a10849c)), closes [#3016](https://github.com/MustardSeedNetworks/seed/issues/3016)
* **ui:** stop page mounts spending the shared rate limit ([#3104](https://github.com/MustardSeedNetworks/seed/issues/3104)) ([853073d](https://github.com/MustardSeedNetworks/seed/commit/853073d5dc6e379aa9f679ae5c663c8808db2d59)), closes [#2691](https://github.com/MustardSeedNetworks/seed/issues/2691)


### Code Refactoring

* **ui:** let the React Compiler hold useAuth and the scan hooks' identities ([#3098](https://github.com/MustardSeedNetworks/seed/issues/3098)) ([9eaece0](https://github.com/MustardSeedNetworks/seed/commit/9eaece014233cad0ea521d8bc2bcf301b88002a3))


### Continuous Integration

* **release:** eject a queued release PR whose changelog misses a commit ([#3100](https://github.com/MustardSeedNetworks/seed/issues/3100)) ([17c92e1](https://github.com/MustardSeedNetworks/seed/commit/17c92e1a7e5991ee620debc16c263580283e0ac4)), closes [#2769](https://github.com/MustardSeedNetworks/seed/issues/2769)


### Miscellaneous

* **deps:** lock file maintenance ([#2964](https://github.com/MustardSeedNetworks/seed/issues/2964)) ([7d17a52](https://github.com/MustardSeedNetworks/seed/commit/7d17a52a0cafc56835c1bbed3c03b3fdc1879c99))
* **deps:** lock file maintenance ([#3113](https://github.com/MustardSeedNetworks/seed/issues/3113)) ([307d9bb](https://github.com/MustardSeedNetworks/seed/commit/307d9bbc3373d301448db83000753c25365d8d0a))
* **deps:** update dependency lint-staged to v17.6.0 ([#2985](https://github.com/MustardSeedNetworks/seed/issues/2985)) ([a8a177b](https://github.com/MustardSeedNetworks/seed/commit/a8a177b9f7ce417f54d1cd7d2d480cc15d613322))

## [0.232.1](https://github.com/MustardSeedNetworks/seed/compare/v0.232.0...v0.232.1) (2026-10-04)


### Bug Fixes

* **api:** answer every error with the JSON ErrorResponse ([#3096](https://github.com/MustardSeedNetworks/seed/issues/3096)) ([5f5d93c](https://github.com/MustardSeedNetworks/seed/commit/5f5d93c238a9748fd2b30f685a348c99ee5a3607)), closes [#2749](https://github.com/MustardSeedNetworks/seed/issues/2749)


### Code Refactoring

* **ui:** let the compiler hold the SSE, log and vulnerability hooks ([#3093](https://github.com/MustardSeedNetworks/seed/issues/3093)) ([9656f24](https://github.com/MustardSeedNetworks/seed/commit/9656f2466bc2445249ed45482de6cbbaad85b5ac))


### Documentation

* **changelog:** record [#3091](https://github.com/MustardSeedNetworks/seed/issues/3091) in v0.232.0 ([#3094](https://github.com/MustardSeedNetworks/seed/issues/3094)) ([47ca820](https://github.com/MustardSeedNetworks/seed/commit/47ca82086f9af788af6b64a3f58f745c36f1cd5b))

## [0.232.0](https://github.com/MustardSeedNetworks/seed/compare/v0.231.0...v0.232.0) (2026-10-04)


### Features

* **listener:** apply v9 and IPFIX sampling rates to flow counts ([#3087](https://github.com/MustardSeedNetworks/seed/issues/3087)) ([2d39fab](https://github.com/MustardSeedNetworks/seed/commit/2d39fabd507aa8377597301dc0c43f324f60eba3))
* **vuln:** let an operator triage a vulnerability finding ([#3086](https://github.com/MustardSeedNetworks/seed/issues/3086)) ([9d969f2](https://github.com/MustardSeedNetworks/seed/commit/9d969f26a1b16e638cdffea3d570f43d6bdc1181))


### Code Refactoring

* **ui:** let the compiler hold the settings hooks' callbacks ([#3088](https://github.com/MustardSeedNetworks/seed/issues/3088)) ([1749cc8](https://github.com/MustardSeedNetworks/seed/commit/1749cc8f828f2ae91a4af54ea719c1239d8588d4))

### Also shipped in this release

<!-- Added by scripts/check-release-changelog.py: these commits are
     contained in the tag but were absent from the generated
     changelog, because they merged after release-please last
     regenerated the release PR. -->

* **listener:** collect sflow v5 flow samples on the flow collector ([#3091](https://github.com/MustardSeedNetworks/seed/issues/3091)) ([5465751a](https://github.com/MustardSeedNetworks/seed/commit/5465751ad47c899e3de1768906ffeccfe014c8c6)) — _Features_

## [0.231.0](https://github.com/MustardSeedNetworks/seed/compare/v0.230.0...v0.231.0) (2026-10-04)


### Features

* **listener:** collect NetFlow v5/v9 and IPFIX flows ([#3085](https://github.com/MustardSeedNetworks/seed/issues/3085)) ([3832d96](https://github.com/MustardSeedNetworks/seed/commit/3832d9682de5dbf229e7cde80cb62d0bc1b91246))


### Bug Fixes

* **ui:** store the sidebar collapse state under a seed key ([#3081](https://github.com/MustardSeedNetworks/seed/issues/3081)) ([8d0009f](https://github.com/MustardSeedNetworks/seed/commit/8d0009f10d8bf05777d9bbabf859dded30bbc4e6)), closes [#2527](https://github.com/MustardSeedNetworks/seed/issues/2527)


### Code Refactoring

* **ui:** let the React Compiler hold the hooks' callback identities ([#3084](https://github.com/MustardSeedNetworks/seed/issues/3084)) ([46c00d6](https://github.com/MustardSeedNetworks/seed/commit/46c00d6da3d74ebb945742ca241f98187c7a7a13))

## [0.230.0](https://github.com/MustardSeedNetworks/seed/compare/v0.229.0...v0.230.0) (2026-10-04)


### Features

* **reports:** forecast when each interface's busy hour reaches capacity ([#3078](https://github.com/MustardSeedNetworks/seed/issues/3078)) ([f66ce82](https://github.com/MustardSeedNetworks/seed/commit/f66ce82162b082c4abb2fbec0f069798016c85e6)), closes [#3077](https://github.com/MustardSeedNetworks/seed/issues/3077)


### Bug Fixes

* **ui:** paint unrecognised alert severities unknown, not calm ([#3076](https://github.com/MustardSeedNetworks/seed/issues/3076)) ([d9eeb86](https://github.com/MustardSeedNetworks/seed/commit/d9eeb86d0023e7b42515c617e44db563979f69a5)), closes [#2526](https://github.com/MustardSeedNetworks/seed/issues/2526)

## [0.229.0](https://github.com/MustardSeedNetworks/seed/compare/v0.228.0...v0.229.0) (2026-10-04)


### Features

* **reports:** add a daily network summary over interfaces, alerts, topology and probes ([#3072](https://github.com/MustardSeedNetworks/seed/issues/3072)) ([52f0ced](https://github.com/MustardSeedNetworks/seed/commit/52f0cedfeaa591e34aea615f3eb1313fc0d73325)), closes [#3071](https://github.com/MustardSeedNetworks/seed/issues/3071)


### Code Refactoring

* **ui:** let the React Compiler hold the contexts' identities ([#3067](https://github.com/MustardSeedNetworks/seed/issues/3067)) ([ed0746d](https://github.com/MustardSeedNetworks/seed/commit/ed0746dc0086e3c88d2173014499bd259b265944))

## [0.228.0](https://github.com/MustardSeedNetworks/seed/compare/v0.227.1...v0.228.0) (2026-10-04)


### Features

* **alerts:** explain each correlated alert cluster in plain language ([#3065](https://github.com/MustardSeedNetworks/seed/issues/3065)) ([d881dbb](https://github.com/MustardSeedNetworks/seed/commit/d881dbb4e720db5c21df97915cfcf98124d6df9c))
* **api:** adopt foundation httpserver so plaintext on the TLS port gets a 308 ([#3063](https://github.com/MustardSeedNetworks/seed/issues/3063)) ([63269e6](https://github.com/MustardSeedNetworks/seed/commit/63269e62b2088a17c8ec8347405d209beddc3244)), closes [#3062](https://github.com/MustardSeedNetworks/seed/issues/3062)
* **reports:** add the schedule routes so scheduled reports can fire ([#3051](https://github.com/MustardSeedNetworks/seed/issues/3051)) ([b9db467](https://github.com/MustardSeedNetworks/seed/commit/b9db4676c3749d7e3945f38d96a45020c94869d4))


### Bug Fixes

* **build:** wire deploy-validate.sh into make so installs are checked ([#3070](https://github.com/MustardSeedNetworks/seed/issues/3070)) ([0afdf1c](https://github.com/MustardSeedNetworks/seed/commit/0afdf1c791d17d45b0893a57f04a3ce361c156da)), closes [#3069](https://github.com/MustardSeedNetworks/seed/issues/3069)
* **vuln:** persist scan findings so reports and exports include them ([#3060](https://github.com/MustardSeedNetworks/seed/issues/3060)) ([fabff35](https://github.com/MustardSeedNetworks/seed/commit/fabff354a7a6e343e0290706da85b4734e1a568c)), closes [#2628](https://github.com/MustardSeedNetworks/seed/issues/2628)

## [0.227.1](https://github.com/MustardSeedNetworks/seed/compare/v0.227.0...v0.227.1) (2026-10-04)


### Bug Fixes

* **i18n:** clear the copy the tightened shared gate finds ([#3057](https://github.com/MustardSeedNetworks/seed/issues/3057)) ([57badde](https://github.com/MustardSeedNetworks/seed/commit/57badde2d96a84f8cd70f48352b5414a94eb761b))
* **reporting:** read gateway telemetry and keep speed tests for the report ([#3058](https://github.com/MustardSeedNetworks/seed/issues/3058)) ([7596456](https://github.com/MustardSeedNetworks/seed/commit/7596456d2d4e94b8ffa0b7dcfb65fc31eb7d58b6)), closes [#2623](https://github.com/MustardSeedNetworks/seed/issues/2623)

## [0.227.0](https://github.com/MustardSeedNetworks/seed/compare/v0.226.0...v0.227.0) (2026-10-04)


### Features

* **listener:** accept SNMPv3 traps from vault users ([#3054](https://github.com/MustardSeedNetworks/seed/issues/3054)) ([ef0182c](https://github.com/MustardSeedNetworks/seed/commit/ef0182c94ade9a0ae20941e7ff7d9e6cd43c0f98))


### Bug Fixes

* **timeseries:** record link, gateway and DNS health into metrics ([#3049](https://github.com/MustardSeedNetworks/seed/issues/3049)) ([d802d1b](https://github.com/MustardSeedNetworks/seed/commit/d802d1b49b5984968f0e0427875f2081917d2678))

## [0.226.0](https://github.com/MustardSeedNetworks/seed/compare/v0.225.0...v0.226.0) (2026-10-04)


### Features

* **alerts:** forward alerts to a syslog collector ([#3039](https://github.com/MustardSeedNetworks/seed/issues/3039)) ([8c2ecde](https://github.com/MustardSeedNetworks/seed/commit/8c2ecde3540e85b377a2ba702dbfa1991bf06aff)), closes [#3037](https://github.com/MustardSeedNetworks/seed/issues/3037)


### Bug Fixes

* **capture:** stop LLDP, CDP, EDP and Wi-Fi captures on a quiet interface ([#3043](https://github.com/MustardSeedNetworks/seed/issues/3043)) ([d5653a2](https://github.com/MustardSeedNetworks/seed/commit/d5653a25e78d6c5a75429529441a0d1d0e8b9454)), closes [#2862](https://github.com/MustardSeedNetworks/seed/issues/2862)
* **ui:** move the palette into theme/ and block raw hex in CSS ([#3042](https://github.com/MustardSeedNetworks/seed/issues/3042)) ([a0ae4e3](https://github.com/MustardSeedNetworks/seed/commit/a0ae4e34c71fc28e951bd869fb927d4754caf46d))


### Documentation

* **adr:** link the fleet API styles decision from the ADR index ([#3044](https://github.com/MustardSeedNetworks/seed/issues/3044)) ([fa27dec](https://github.com/MustardSeedNetworks/seed/commit/fa27decb26891a02e33a1266d544ae861f67f5e4))
* **changelog:** record [#3041](https://github.com/MustardSeedNetworks/seed/issues/3041) in v0.225.0 ([#3047](https://github.com/MustardSeedNetworks/seed/issues/3047)) ([83b7f81](https://github.com/MustardSeedNetworks/seed/commit/83b7f810bf10d5de4f95c5c84738059f2ad294e3))

## [0.225.0](https://github.com/MustardSeedNetworks/seed/compare/v0.224.1...v0.225.0) (2026-10-04)


### Features

* **alerts:** escalate an unacknowledged alert through per-rule stages ([#3033](https://github.com/MustardSeedNetworks/seed/issues/3033)) ([a6de533](https://github.com/MustardSeedNetworks/seed/commit/a6de533bb1176f8a08146ee178f018c3235b53f7)), closes [#3032](https://github.com/MustardSeedNetworks/seed/issues/3032)


### Bug Fixes

* **dns:** send a lookup outcome code and word it in the card ([#3036](https://github.com/MustardSeedNetworks/seed/issues/3036)) ([0992f55](https://github.com/MustardSeedNetworks/seed/commit/0992f554de2674249c416c0ced4274d95efdc05f))

### Also shipped in this release

<!-- Added by scripts/check-release-changelog.py: these commits are
     contained in the tag but were absent from the generated
     changelog, because they merged after release-please last
     regenerated the release PR. -->

* run the NIAC pack acceptance nightly against the latest release ([#3041](https://github.com/MustardSeedNetworks/seed/issues/3041)) ([11ee38bc](https://github.com/MustardSeedNetworks/seed/commit/11ee38bc90f77eca33b5eb8a44d4a2da36275780)) — _Continuous Integration_

## [0.224.1](https://github.com/MustardSeedNetworks/seed/compare/v0.224.0...v0.224.1) (2026-10-04)


### Bug Fixes

* **wifi:** name the rules that need a capture source ([#3028](https://github.com/MustardSeedNetworks/seed/issues/3028)) ([4b57653](https://github.com/MustardSeedNetworks/seed/commit/4b576536070bd4c485135978135ebf64be0b1230)), closes [#2351](https://github.com/MustardSeedNetworks/seed/issues/2351)


### Tests

* **snmp:** check the alert pipeline against a NIAC link fault on every pack ([#3031](https://github.com/MustardSeedNetworks/seed/issues/3031)) ([5eaff46](https://github.com/MustardSeedNetworks/seed/commit/5eaff46993283a67d78b9097dde242716791b8f4)), closes [#3030](https://github.com/MustardSeedNetworks/seed/issues/3030)

## [0.224.0](https://github.com/MustardSeedNetworks/seed/compare/v0.223.0...v0.224.0) (2026-10-04)


### Features

* **snmp:** collect and rate the EtherLike-MIB dot3StatsTable ([#3021](https://github.com/MustardSeedNetworks/seed/issues/3021)) ([3fc2dd6](https://github.com/MustardSeedNetworks/seed/commit/3fc2dd6afa64390dd5655f253fed9deba50ac708)), closes [#3020](https://github.com/MustardSeedNetworks/seed/issues/3020)


### Bug Fixes

* **license:** gate estate_polling, server_monitoring and bgp_monitoring ([#3003](https://github.com/MustardSeedNetworks/seed/issues/3003)) ([8087136](https://github.com/MustardSeedNetworks/seed/commit/8087136490b532d51af4142c01546a49b6942e6c))
* **vuln:** scan only the named device, and reload when the scan finishes ([#3017](https://github.com/MustardSeedNetworks/seed/issues/3017)) ([af66bfe](https://github.com/MustardSeedNetworks/seed/commit/af66bfe3e11e52dddf4c2c7939c4072f076c4325)), closes [#2960](https://github.com/MustardSeedNetworks/seed/issues/2960)


### Tests

* **topology:** check seed's topology against NIAC's six packs ([#3019](https://github.com/MustardSeedNetworks/seed/issues/3019)) ([b696c77](https://github.com/MustardSeedNetworks/seed/commit/b696c77083441ab1b68cba9107090c18351e4206)), closes [#3018](https://github.com/MustardSeedNetworks/seed/issues/3018)


### Continuous Integration

* **release:** declare the artifacts each release publishes ([#3014](https://github.com/MustardSeedNetworks/seed/issues/3014)) ([4d14237](https://github.com/MustardSeedNetworks/seed/commit/4d1423740902d821c777a146e1f29958ad24a5d4)), closes [#3013](https://github.com/MustardSeedNetworks/seed/issues/3013)

## [0.223.0](https://github.com/MustardSeedNetworks/seed/compare/v0.222.0...v0.223.0) (2026-10-04)


### Features

* **alerts:** email alert delivery over SMTP, outcome recorded per channel ([#3000](https://github.com/MustardSeedNetworks/seed/issues/3000)) ([eb0c21c](https://github.com/MustardSeedNetworks/seed/commit/eb0c21cdba740862c1e1c5f6009adb6d682b85a0))


### Documentation

* **adr:** ADR-0033 interface counter pipeline (P-A5) ([#3011](https://github.com/MustardSeedNetworks/seed/issues/3011)) ([35bb508](https://github.com/MustardSeedNetworks/seed/commit/35bb5085535d739850c02ba5742d1f1358018508)), closes [#3010](https://github.com/MustardSeedNetworks/seed/issues/3010)

## [0.222.0](https://github.com/MustardSeedNetworks/seed/compare/v0.221.4...v0.222.0) (2026-10-04)


### Features

* **polling:** rate interface counters on every if_table poll ([#3006](https://github.com/MustardSeedNetworks/seed/issues/3006)) ([28d0647](https://github.com/MustardSeedNetworks/seed/commit/28d0647e79b9be7a807b80b78a4951dffbca76dc)), closes [#3001](https://github.com/MustardSeedNetworks/seed/issues/3001)


### Bug Fixes

* **snmp:** run the NIAC pack acceptance against pool attachments ([#3007](https://github.com/MustardSeedNetworks/seed/issues/3007)) ([c73f283](https://github.com/MustardSeedNetworks/seed/commit/c73f283ddb86b872b376c632e060a9c646e31f83)), closes [#2984](https://github.com/MustardSeedNetworks/seed/issues/2984)


### Documentation

* **changelog:** record [#2999](https://github.com/MustardSeedNetworks/seed/issues/2999) in v0.221.4 ([#3005](https://github.com/MustardSeedNetworks/seed/issues/3005)) ([e5bce76](https://github.com/MustardSeedNetworks/seed/commit/e5bce7689226b91253c84c9bb289545066103780))

## [0.221.4](https://github.com/MustardSeedNetworks/seed/compare/v0.221.3...v0.221.4) (2026-10-04)


### Bug Fixes

* **deps:** update go dependencies ([#2982](https://github.com/MustardSeedNetworks/seed/issues/2982)) ([1b2970e](https://github.com/MustardSeedNetworks/seed/commit/1b2970ea433905d3999aaeaf4579b5413df55349))
* **discovery:** rate interface errors between readings, not lifetime totals ([#2993](https://github.com/MustardSeedNetworks/seed/issues/2993)) ([44d342a](https://github.com/MustardSeedNetworks/seed/commit/44d342aa910bd815f8f16b40b990933926d73645)), closes [#2753](https://github.com/MustardSeedNetworks/seed/issues/2753)


### Documentation

* **changelog:** record [#2977](https://github.com/MustardSeedNetworks/seed/issues/2977) in v0.221.3 ([#2998](https://github.com/MustardSeedNetworks/seed/issues/2998)) ([774f0e3](https://github.com/MustardSeedNetworks/seed/commit/774f0e3917dd59d2c87f05c9859cc2690903b8e0))

### Also shipped in this release

<!-- Added by scripts/check-release-changelog.py: these commits are
     contained in the tag but were absent from the generated
     changelog, because they merged after release-please last
     regenerated the release PR. -->

* **deps:** update module github.com/mustardseednetworks/foundation to v0.7.0 ([#2999](https://github.com/MustardSeedNetworks/seed/issues/2999)) ([16ed7e6a](https://github.com/MustardSeedNetworks/seed/commit/16ed7e6a0a96290276fd1838391fb22d4f6a56aa)) — _Bug Fixes_

## [0.221.3](https://github.com/MustardSeedNetworks/seed/compare/v0.221.2...v0.221.3) (2026-10-03)


### Bug Fixes

* **ci:** drop ts-prune, which pulls an unpatched braces advisory ([#2990](https://github.com/MustardSeedNetworks/seed/issues/2990)) ([7a3b2ea](https://github.com/MustardSeedNetworks/seed/commit/7a3b2ead05104eef5cc94401284d57f3facdd801))
* **config:** restore every section of a config backup ([#2987](https://github.com/MustardSeedNetworks/seed/issues/2987)) ([94ca28d](https://github.com/MustardSeedNetworks/seed/commit/94ca28dd08ea9ef867f4631b876524fc0e790740)), closes [#2928](https://github.com/MustardSeedNetworks/seed/issues/2928)
* **packaging:** keep seed running across an RPM upgrade ([#2981](https://github.com/MustardSeedNetworks/seed/issues/2981)) ([fe7a972](https://github.com/MustardSeedNetworks/seed/commit/fe7a97256ef5ad43cfd74b13e813e97250974af7)), closes [#2861](https://github.com/MustardSeedNetworks/seed/issues/2861)

### Also shipped in this release

<!-- Added by scripts/check-release-changelog.py: these commits are
     contained in the tag but were absent from the generated
     changelog, because they merged after release-please last
     regenerated the release PR. -->

* **ui:** turn off TOTP from the MFA card ([#2977](https://github.com/MustardSeedNetworks/seed/issues/2977)) ([edeeb35f](https://github.com/MustardSeedNetworks/seed/commit/edeeb35f39c85af1039aaef4f00bc31da056198f)) — _Features_

## [0.221.2](https://github.com/MustardSeedNetworks/seed/compare/v0.221.1...v0.221.2) (2026-10-03)


### Bug Fixes

* **license:** report a spent or foreign licence as Free on the status surfaces ([#2973](https://github.com/MustardSeedNetworks/seed/issues/2973)) ([ceed541](https://github.com/MustardSeedNetworks/seed/commit/ceed541993d55a917844d29cf1f73ab42e7e873e)), closes [#2704](https://github.com/MustardSeedNetworks/seed/issues/2704)
* **ui:** open vulnerability details from the CVE badge, as a real dialog ([#2961](https://github.com/MustardSeedNetworks/seed/issues/2961)) ([f222e4e](https://github.com/MustardSeedNetworks/seed/commit/f222e4e8bc7b02a045f2d2bf3efe470afe60b99a)), closes [#2640](https://github.com/MustardSeedNetworks/seed/issues/2640)
* **ui:** read discovery and vulnerability settings with the wire's keys ([#2972](https://github.com/MustardSeedNetworks/seed/issues/2972)) ([179f53b](https://github.com/MustardSeedNetworks/seed/commit/179f53b5c880d8a828f5aa74e377129af99e64ac)), closes [#2687](https://github.com/MustardSeedNetworks/seed/issues/2687)


### Miscellaneous

* **deps:** update dependency @types/node to v26.6.3 ([#2974](https://github.com/MustardSeedNetworks/seed/issues/2974)) ([c680cb7](https://github.com/MustardSeedNetworks/seed/commit/c680cb7ef0a91663c48108c5588091326057f51c))

## [0.221.1](https://github.com/MustardSeedNetworks/seed/compare/v0.221.0...v0.221.1) (2026-10-02)


### Bug Fixes

* **license:** grant only the live licence and say why a damaged one is Free ([#2968](https://github.com/MustardSeedNetworks/seed/issues/2968)) ([7866d50](https://github.com/MustardSeedNetworks/seed/commit/7866d50e70eabc1d916e949c4f0bb51194638c8d))
* **ui:** stop scroll anchoring moving the virtualised discovery table ([#2966](https://github.com/MustardSeedNetworks/seed/issues/2966)) ([563b8e3](https://github.com/MustardSeedNetworks/seed/commit/563b8e3c23cd67f39b4acdf7c6b0074796aff434)), closes [#2962](https://github.com/MustardSeedNetworks/seed/issues/2962)

## [0.221.0](https://github.com/MustardSeedNetworks/seed/compare/v0.220.3...v0.221.0) (2026-10-02)


### Features

* **path:** show each hop's own route toward the trace target ([#2963](https://github.com/MustardSeedNetworks/seed/issues/2963)) ([d00ac5d](https://github.com/MustardSeedNetworks/seed/commit/d00ac5dc6dd11d3d04f6fb1746209265a623a2ff))


### Bug Fixes

* **snmp:** read RFC 1213 ipRouteTable when the CIDR route tables are empty ([#2957](https://github.com/MustardSeedNetworks/seed/issues/2957)) ([15b0e8a](https://github.com/MustardSeedNetworks/seed/commit/15b0e8a281b08963439c530cb15c8148e74cef47))


### Continuous Integration

* **e2e:** run WebKit on Ubuntu 26.04 to avoid bundled libsoup 3.6.5 ([#2965](https://github.com/MustardSeedNetworks/seed/issues/2965)) ([44d4560](https://github.com/MustardSeedNetworks/seed/commit/44d4560c3200b5ae6b85349bcc7720ba54df34c5))


### Miscellaneous

* **deps:** lock file maintenance ([#2958](https://github.com/MustardSeedNetworks/seed/issues/2958)) ([a97b7f9](https://github.com/MustardSeedNetworks/seed/commit/a97b7f9f97ef8a08c20e7ccf43b5a571b75a3a2a))
* **discovery:** refresh embedded IEEE OUI registry (20261001) ([#2936](https://github.com/MustardSeedNetworks/seed/issues/2936)) ([836c57a](https://github.com/MustardSeedNetworks/seed/commit/836c57abedf6441b1d8d86adec6ee3f655dc0a5b))

## [0.220.3](https://github.com/MustardSeedNetworks/seed/compare/v0.220.2...v0.220.3) (2026-10-02)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.48.0 ([#2933](https://github.com/MustardSeedNetworks/seed/issues/2933)) ([726c881](https://github.com/MustardSeedNetworks/seed/commit/726c8812f8baca26d02048104e5a558628d22069))
* reject passkey login on persistence failure ([#2814](https://github.com/MustardSeedNetworks/seed/issues/2814)) ([f9a371e](https://github.com/MustardSeedNetworks/seed/commit/f9a371eefd9c10508f1cd657c16411b1569d2a27))
* require opt-in for password breach checks ([#2813](https://github.com/MustardSeedNetworks/seed/issues/2813)) ([a8516d5](https://github.com/MustardSeedNetworks/seed/commit/a8516d55ac29517fbb56ea7fe3e644ff0727f3e0))


### Tests

* **e2e:** require a device in every learned site network ([#2950](https://github.com/MustardSeedNetworks/seed/issues/2950)) ([03cceec](https://github.com/MustardSeedNetworks/seed/commit/03cceecd4e5b876ecb46220bcfaaa7ce12e76957)), closes [#2695](https://github.com/MustardSeedNetworks/seed/issues/2695)


### Miscellaneous

* **deploy:** drop the dead SEED_DATA_DIR and unreferenced package scripts ([#2954](https://github.com/MustardSeedNetworks/seed/issues/2954)) ([f4733bc](https://github.com/MustardSeedNetworks/seed/commit/f4733bcfa46d2aec10aa1421d6366b5b92562f32)), closes [#2638](https://github.com/MustardSeedNetworks/seed/issues/2638)
* **deps:** lock file maintenance ([#2808](https://github.com/MustardSeedNetworks/seed/issues/2808)) ([33a4906](https://github.com/MustardSeedNetworks/seed/commit/33a4906717f035544ec1875632b45239a5462e74))

## [0.220.2](https://github.com/MustardSeedNetworks/seed/compare/v0.220.1...v0.220.2) (2026-10-02)


### Documentation

* stop promising a published macOS .pkg; drop stale pins and dead scripts ([#2953](https://github.com/MustardSeedNetworks/seed/issues/2953)) ([ea2c6b8](https://github.com/MustardSeedNetworks/seed/commit/ea2c6b896bb9082cd103eb918dc471efc309605c)), closes [#2637](https://github.com/MustardSeedNetworks/seed/issues/2637)


### Tests

* **e2e:** say where focus went when a focus assertion fails ([#2951](https://github.com/MustardSeedNetworks/seed/issues/2951)) ([b0fdb99](https://github.com/MustardSeedNetworks/seed/commit/b0fdb99e85619b972f4bad2bb206d76e0a8ef9aa))

## [0.220.1](https://github.com/MustardSeedNetworks/seed/compare/v0.220.0...v0.220.1) (2026-10-02)


### Bug Fixes

* **discovery:** sweep the live /24s of a learned summary ([#2949](https://github.com/MustardSeedNetworks/seed/issues/2949)) ([4a5a0d0](https://github.com/MustardSeedNetworks/seed/commit/4a5a0d05cdf55e49a9b460e92be46ff46cccfafa))
* **i18n:** gate every locale namespace for en/es parity ([#2943](https://github.com/MustardSeedNetworks/seed/issues/2943)) ([738cf98](https://github.com/MustardSeedNetworks/seed/commit/738cf98446d8629e03c4cf084c148d8c51c78149)), closes [#2639](https://github.com/MustardSeedNetworks/seed/issues/2639)
* **probe:** lock the HTTP trace and time tcp to the dial that connected ([#2947](https://github.com/MustardSeedNetworks/seed/issues/2947)) ([c5d98c0](https://github.com/MustardSeedNetworks/seed/commit/c5d98c0dd491d8a584bd459f8d8ceb2913f5c594)), closes [#2630](https://github.com/MustardSeedNetworks/seed/issues/2630)
* **test:** migrate the test database once per binary and close the gateway pinger ([#2946](https://github.com/MustardSeedNetworks/seed/issues/2946)) ([587378d](https://github.com/MustardSeedNetworks/seed/commit/587378d84d501125f98716b3a4562451dbbd0f6b))
* **ui:** leave Escape to a modal opened over a hovered tooltip ([#2948](https://github.com/MustardSeedNetworks/seed/issues/2948)) ([65332f2](https://github.com/MustardSeedNetworks/seed/commit/65332f22231c318e7d8d0a468b362e5723ba94ec)), closes [#2893](https://github.com/MustardSeedNetworks/seed/issues/2893)

## [0.220.0](https://github.com/MustardSeedNetworks/seed/compare/v0.219.0...v0.220.0) (2026-10-01)


### Features

* **settings:** name the device and show it in the header and tab title ([#2929](https://github.com/MustardSeedNetworks/seed/issues/2929)) ([f9c8743](https://github.com/MustardSeedNetworks/seed/commit/f9c8743fed12881c1540db16c8e28bdb077b93d4))


### Bug Fixes

* **ci:** remove steps that check nothing and run i18n on locale PRs ([#2935](https://github.com/MustardSeedNetworks/seed/issues/2935)) ([5a44fff](https://github.com/MustardSeedNetworks/seed/commit/5a44fffa6baa210f24725059df4d6b68dedcee79)), closes [#2636](https://github.com/MustardSeedNetworks/seed/issues/2636)
* **i18n:** render API messages that take data and write the missing copy ([#2932](https://github.com/MustardSeedNetworks/seed/issues/2932)) ([35fd9bd](https://github.com/MustardSeedNetworks/seed/commit/35fd9bd5014d82c570c2fc143ca59e2023be4741)), closes [#2299](https://github.com/MustardSeedNetworks/seed/issues/2299)
* **ui:** close the Bluetooth table on Escape and return focus from dialogs ([#2942](https://github.com/MustardSeedNetworks/seed/issues/2942)) ([eb4a6c1](https://github.com/MustardSeedNetworks/seed/commit/eb4a6c1535a3eedc0233489471c2b961a9865f78))
* **ui:** name withheld Wi-Fi clients as a Pro boundary, not zero ([#2934](https://github.com/MustardSeedNetworks/seed/issues/2934)) ([2059b7a](https://github.com/MustardSeedNetworks/seed/commit/2059b7aeec68f5f4f49bbb72110608fc5d2aa733)), closes [#2889](https://github.com/MustardSeedNetworks/seed/issues/2889)


### Tests

* **e2e:** gate every page and overlay on axe and keyboard focus ([#2937](https://github.com/MustardSeedNetworks/seed/issues/2937)) ([415aaf8](https://github.com/MustardSeedNetworks/seed/commit/415aaf8c8984ec869822d1a9447239aad5aa6082))
* **storybook:** gate the five excluded stories and expanded settings sections ([#2941](https://github.com/MustardSeedNetworks/seed/issues/2941)) ([c74e25e](https://github.com/MustardSeedNetworks/seed/commit/c74e25e9a9f8b64273c785742a935901c1974a36))


### Miscellaneous

* **deps:** update dependency vite to v8.3.1 ([#2939](https://github.com/MustardSeedNetworks/seed/issues/2939)) ([885b72f](https://github.com/MustardSeedNetworks/seed/commit/885b72f3f4e4c3cefbf5bdc1bf88d29602ca8850))
* **deps:** update github/codeql-action action to v4.38.2 ([#2940](https://github.com/MustardSeedNetworks/seed/issues/2940)) ([dc31d65](https://github.com/MustardSeedNetworks/seed/commit/dc31d65e6a588bfdc461eadb82290bfbb4f4a2a4))

## [0.219.0](https://github.com/MustardSeedNetworks/seed/compare/v0.218.0...v0.219.0) (2026-10-01)


### Features

* **settings:** discovery timing in minutes and seconds; drop the timers nothing read ([#2927](https://github.com/MustardSeedNetworks/seed/issues/2927)) ([38515f2](https://github.com/MustardSeedNetworks/seed/commit/38515f2f796cb9dd843a3204dbc783869b7e537a)), closes [#491](https://github.com/MustardSeedNetworks/seed/issues/491)
* **ui:** collapse the Network card's secondary facts into a Details group ([#2924](https://github.com/MustardSeedNetworks/seed/issues/2924)) ([a2fdc4c](https://github.com/MustardSeedNetworks/seed/commit/a2fdc4c7e783cbd8aff9087e927771d54e9f1653)), closes [#123](https://github.com/MustardSeedNetworks/seed/issues/123)

## [0.218.0](https://github.com/MustardSeedNetworks/seed/compare/v0.217.5...v0.218.0) (2026-09-30)


### Features

* **ui:** fit the discovery table to the modal and virtualise long lists ([#2920](https://github.com/MustardSeedNetworks/seed/issues/2920)) ([f94ab70](https://github.com/MustardSeedNetworks/seed/commit/f94ab70e31e9e7da40e389e6428211ae49f54a3a))


### Bug Fixes

* **ui:** move a dialog's initial focus at once, and steady the discovery-table E2E ([#2923](https://github.com/MustardSeedNetworks/seed/issues/2923)) ([7ad5d53](https://github.com/MustardSeedNetworks/seed/commit/7ad5d53bba9d7f58bfeb67e563172b1bf7bd33d9)), closes [#2922](https://github.com/MustardSeedNetworks/seed/issues/2922)


### Performance Improvements

* **ui:** lazy-load the drawers, gate screens and Spanish locale ([#2918](https://github.com/MustardSeedNetworks/seed/issues/2918)) ([cd44602](https://github.com/MustardSeedNetworks/seed/commit/cd44602d6cbc235425b445588e304a7c48af2d99)), closes [#2917](https://github.com/MustardSeedNetworks/seed/issues/2917)

## [0.217.5](https://github.com/MustardSeedNetworks/seed/compare/v0.217.4...v0.217.5) (2026-09-30)


### Bug Fixes

* **deps:** update dependency wouter to v3.11.1 ([#2915](https://github.com/MustardSeedNetworks/seed/issues/2915)) ([902a7c1](https://github.com/MustardSeedNetworks/seed/commit/902a7c11cf6f0013b7305f2f3b771ade373c4d24))

## [0.217.4](https://github.com/MustardSeedNetworks/seed/compare/v0.217.3...v0.217.4) (2026-09-29)


### Miscellaneous

* **deps:** update dependency jsdom to v30.1.1 ([#2913](https://github.com/MustardSeedNetworks/seed/issues/2913)) ([03f31cc](https://github.com/MustardSeedNetworks/seed/commit/03f31cc65b445e2bdcc2281619db06a28d2f23f6))

## [0.217.3](https://github.com/MustardSeedNetworks/seed/compare/v0.217.2...v0.217.3) (2026-09-28)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.103.2 ([#2910](https://github.com/MustardSeedNetworks/seed/issues/2910)) ([5a23266](https://github.com/MustardSeedNetworks/seed/commit/5a23266f39ecbd11075280ee4ca3431133ee5fde))
* **deps:** update dependency react-i18next to v17.0.15 ([#2911](https://github.com/MustardSeedNetworks/seed/issues/2911)) ([0465c91](https://github.com/MustardSeedNetworks/seed/commit/0465c9114736bd6fd92cb9c257fe1ae742cd2087))

## [0.217.2](https://github.com/MustardSeedNetworks/seed/compare/v0.217.1...v0.217.2) (2026-09-27)


### Miscellaneous

* **deps:** update pre-commit hook davidanson/markdownlint-cli2 to v0.23.3 ([#2907](https://github.com/MustardSeedNetworks/seed/issues/2907)) ([7fe9e90](https://github.com/MustardSeedNetworks/seed/commit/7fe9e9005506386c89ea50c4d9905925479436ea))

## [0.217.1](https://github.com/MustardSeedNetworks/seed/compare/v0.217.0...v0.217.1) (2026-09-26)


### Bug Fixes

* **ui:** throw a typed ApiError for non-2xx responses ([#2901](https://github.com/MustardSeedNetworks/seed/issues/2901)) ([4172bd4](https://github.com/MustardSeedNetworks/seed/commit/4172bd41c40bbd40f010485ecda103dcc6e0a0ca)), closes [#763](https://github.com/MustardSeedNetworks/seed/issues/763)


### Continuous Integration

* **i18n:** gate hardcoded copy with the shared i18n check ([#2899](https://github.com/MustardSeedNetworks/seed/issues/2899)) ([707d288](https://github.com/MustardSeedNetworks/seed/commit/707d288a4f507b4937d0a390085fdf28f8823a43)), closes [#2898](https://github.com/MustardSeedNetworks/seed/issues/2898)

## [0.217.0](https://github.com/MustardSeedNetworks/seed/compare/v0.216.0...v0.217.0) (2026-09-26)


### Features

* **capture:** summarize a finished capture's traffic ([#239](https://github.com/MustardSeedNetworks/seed/issues/239)) ([#2895](https://github.com/MustardSeedNetworks/seed/issues/2895)) ([7035d76](https://github.com/MustardSeedNetworks/seed/commit/7035d7643147060da62b2e44c573bcdf3e8e6ffb))


### Bug Fixes

* **api:** gate the probe and fingerprint routes at operator ([#2897](https://github.com/MustardSeedNetworks/seed/issues/2897)) ([a0acb15](https://github.com/MustardSeedNetworks/seed/commit/a0acb15d05d20a2ba662a9c77050e0de69b14b82)), closes [#2635](https://github.com/MustardSeedNetworks/seed/issues/2635)

## [0.216.0](https://github.com/MustardSeedNetworks/seed/compare/v0.215.0...v0.216.0) (2026-09-26)


### Features

* **wifi:** retier airspace and anomalies to Starter, clients to Pro ([#2890](https://github.com/MustardSeedNetworks/seed/issues/2890)) ([d5ac3c9](https://github.com/MustardSeedNetworks/seed/commit/d5ac3c97829b2da44ea9c026fe163e477587d376))


### Bug Fixes

* **security:** replace gosec G703 exclusions with os.Root confinement ([#2892](https://github.com/MustardSeedNetworks/seed/issues/2892)) ([16a72dc](https://github.com/MustardSeedNetworks/seed/commit/16a72dc54b130b3e0035b997a54d2be5f0197e3b))

## [0.215.0](https://github.com/MustardSeedNetworks/seed/compare/v0.214.97...v0.215.0) (2026-09-26)


### Features

* **wifi:** report the rules that need capture as unavailable ([#2883](https://github.com/MustardSeedNetworks/seed/issues/2883)) ([639f51a](https://github.com/MustardSeedNetworks/seed/commit/639f51ad1e9103e4ec1f59f8babe7a2dc6667a83))


### Continuous Integration

* **conformance:** pin the policy repo past the OIDC fix ([#2885](https://github.com/MustardSeedNetworks/seed/issues/2885)) ([9952a8f](https://github.com/MustardSeedNetworks/seed/commit/9952a8f16b92716157df4a90eb866e37988b451b)), closes [#2884](https://github.com/MustardSeedNetworks/seed/issues/2884)


### Miscellaneous

* **release:** bump minor for feat: while below 1.0 ([#2888](https://github.com/MustardSeedNetworks/seed/issues/2888)) ([17ed96e](https://github.com/MustardSeedNetworks/seed/commit/17ed96e6d31e94343a8d4f90c9a297a96e2bb8fe)), closes [#2887](https://github.com/MustardSeedNetworks/seed/issues/2887)

## [0.214.97](https://github.com/MustardSeedNetworks/seed/compare/v0.214.96...v0.214.97) (2026-09-26)


### Features

* **wifi:** feed the airspace from managed-mode scans ([#2880](https://github.com/MustardSeedNetworks/seed/issues/2880)) ([de31358](https://github.com/MustardSeedNetworks/seed/commit/de313589721abbaa0b262a700516bdd33cbaf1b4))


### Bug Fixes

* **ui:** drop variants on [@layer](https://github.com/layer) components classes and gate them ([#2878](https://github.com/MustardSeedNetworks/seed/issues/2878)) ([f7d4047](https://github.com/MustardSeedNetworks/seed/commit/f7d4047eccd4fe991735702969f87d6ef6edb65e)), closes [#2877](https://github.com/MustardSeedNetworks/seed/issues/2877)

## [0.214.96](https://github.com/MustardSeedNetworks/seed/compare/v0.214.95...v0.214.96) (2026-09-26)


### Features

* **wifi:** decode scan-result information elements natively on Linux ([#2876](https://github.com/MustardSeedNetworks/seed/issues/2876)) ([a6c6805](https://github.com/MustardSeedNetworks/seed/commit/a6c68053db23071150933082c60a20d5dd61ae91))


### Miscellaneous

* **deps:** bump toolchain to Go 1.27.1, Node 26.10.0, golangci-lint 2.14.0 ([#2874](https://github.com/MustardSeedNetworks/seed/issues/2874)) ([3f78ddf](https://github.com/MustardSeedNetworks/seed/commit/3f78ddfc0c9f2cc83f670bc8db84fc5e8a2df594))

## [0.214.95](https://github.com/MustardSeedNetworks/seed/compare/v0.214.94...v0.214.95) (2026-09-26)


### Features

* **capture:** record a bounded pcap as a job and download it ([#326](https://github.com/MustardSeedNetworks/seed/issues/326)) ([#2871](https://github.com/MustardSeedNetworks/seed/issues/2871)) ([a33878c](https://github.com/MustardSeedNetworks/seed/commit/a33878c6d3c46c72ee4c96d5ae27897ffda1dcd6))


### Tests

* **snmp:** run the ten collectors against NIAC's six packs ([#2869](https://github.com/MustardSeedNetworks/seed/issues/2869)) ([015f895](https://github.com/MustardSeedNetworks/seed/commit/015f895f4ec0f09f1d0f6934d1bb23bed77a0236))


### Miscellaneous

* **deps:** update dependency @types/node to v26.6.2 ([#2872](https://github.com/MustardSeedNetworks/seed/issues/2872)) ([ff5063e](https://github.com/MustardSeedNetworks/seed/commit/ff5063e6fa718093f993330de02285da8862bf33))

## [0.214.94](https://github.com/MustardSeedNetworks/seed/compare/v0.214.93...v0.214.94) (2026-09-25)


### Miscellaneous

* **deps:** update dependency @babel/core to v8.0.6 ([#2866](https://github.com/MustardSeedNetworks/seed/issues/2866)) ([5287494](https://github.com/MustardSeedNetworks/seed/commit/52874945fa79109fd843e5ec8c4a75d11d576649))
* **deps:** update github/codeql-action action to v4.38.1 ([#2867](https://github.com/MustardSeedNetworks/seed/issues/2867)) ([abaeb49](https://github.com/MustardSeedNetworks/seed/commit/abaeb4949f983352a9eb56b9501f3a7d6363c35c))

## [0.214.93](https://github.com/MustardSeedNetworks/seed/compare/v0.214.92...v0.214.93) (2026-09-25)


### Features

* **diagnostics:** check DSCP marking between two interfaces on one host ([#2863](https://github.com/MustardSeedNetworks/seed/issues/2863)) ([ba4df46](https://github.com/MustardSeedNetworks/seed/commit/ba4df469ff681f73c7bbdf39e391737d4127a7c0))

## [0.214.92](https://github.com/MustardSeedNetworks/seed/compare/v0.214.91...v0.214.92) (2026-09-25)


### Features

* **license:** gate the DSCP preservation check at Pro ([#2859](https://github.com/MustardSeedNetworks/seed/issues/2859)) ([176d64e](https://github.com/MustardSeedNetworks/seed/commit/176d64ed0f546ed7007b2c49f7dd268b74671a02))


### Bug Fixes

* **discovery:** bound the route-table walk and walk it by default ([#2858](https://github.com/MustardSeedNetworks/seed/issues/2858)) ([09f4720](https://github.com/MustardSeedNetworks/seed/commit/09f472082900ea7c6edc9de766c8211ff5507937)), closes [#2833](https://github.com/MustardSeedNetworks/seed/issues/2833)

## [0.214.91](https://github.com/MustardSeedNetworks/seed/compare/v0.214.90...v0.214.91) (2026-09-25)


### Features

* **diagnostics:** check that a path preserves DSCP markings ([#2847](https://github.com/MustardSeedNetworks/seed/issues/2847)) ([ff30032](https://github.com/MustardSeedNetworks/seed/commit/ff300322e36e77f5fe5b212685e71dd48ab51286))


### Bug Fixes

* **ui:** trap focus in the hand-rolled dialogs and fix two copy slips ([#2853](https://github.com/MustardSeedNetworks/seed/issues/2853)) ([a01de3e](https://github.com/MustardSeedNetworks/seed/commit/a01de3ee8aba9d2ec8f5ea3a89e4a08442552656)), closes [#2648](https://github.com/MustardSeedNetworks/seed/issues/2648)


### Tests

* **e2e:** learn site networks behind a routed NIAC pack over veth ([#2855](https://github.com/MustardSeedNetworks/seed/issues/2855)) ([bbc2cd8](https://github.com/MustardSeedNetworks/seed/commit/bbc2cd8f8b2e0281caaece360ebc6eaa68af26d4))

## [0.214.90](https://github.com/MustardSeedNetworks/seed/compare/v0.214.89...v0.214.90) (2026-09-24)


### Bug Fixes

* **discovery:** promote found SNMP agents once a credential is saved ([#2850](https://github.com/MustardSeedNetworks/seed/issues/2850)) ([5c0a834](https://github.com/MustardSeedNetworks/seed/commit/5c0a834ffdd28785b9739c998b3b7547e17fc845))
* **discovery:** sweep the device registry the API lists ([#2852](https://github.com/MustardSeedNetworks/seed/issues/2852)) ([f18934c](https://github.com/MustardSeedNetworks/seed/commit/f18934c0e1057d27fc511c1e0bb28fbb088652df)), closes [#2831](https://github.com/MustardSeedNetworks/seed/issues/2831)

## [0.214.89](https://github.com/MustardSeedNetworks/seed/compare/v0.214.88...v0.214.89) (2026-09-24)


### Bug Fixes

* **ui:** localise the discovery cards and polling target form copy ([#2845](https://github.com/MustardSeedNetworks/seed/issues/2845)) ([4724d03](https://github.com/MustardSeedNetworks/seed/commit/4724d03c5760200bb95be1bf4545289e365be1fd)), closes [#2843](https://github.com/MustardSeedNetworks/seed/issues/2843)
* **ui:** re-copy canonical msn-shared.css with the status pill text tokens ([#2849](https://github.com/MustardSeedNetworks/seed/issues/2849)) ([1e74def](https://github.com/MustardSeedNetworks/seed/commit/1e74def845cd47f4fb7fe3bd0ef42279663cdb60)), closes [#2848](https://github.com/MustardSeedNetworks/seed/issues/2848)

## [0.214.88](https://github.com/MustardSeedNetworks/seed/compare/v0.214.87...v0.214.88) (2026-09-24)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.47.0 ([#2841](https://github.com/MustardSeedNetworks/seed/issues/2841)) ([a0d5852](https://github.com/MustardSeedNetworks/seed/commit/a0d58526e7a8ecac818b0e7b48d650c2e50a980e))
* **ui:** translate the shared chrome's accessible names and placeholders ([#2840](https://github.com/MustardSeedNetworks/seed/issues/2840)) ([a57f105](https://github.com/MustardSeedNetworks/seed/commit/a57f1057ecc3877b72b73d6f09851fedf91930fa)), closes [#2839](https://github.com/MustardSeedNetworks/seed/issues/2839)

## [0.214.87](https://github.com/MustardSeedNetworks/seed/compare/v0.214.86...v0.214.87) (2026-09-24)


### Bug Fixes

* **ui:** give pill text a -strong token measured on its own wash ([#2830](https://github.com/MustardSeedNetworks/seed/issues/2830)) ([e144881](https://github.com/MustardSeedNetworks/seed/commit/e144881bf7adc97b91fc1e1757462d63891886b0))


### Tests

* **ui:** put the last three settings sections under the locale-copy suite ([#2836](https://github.com/MustardSeedNetworks/seed/issues/2836)) ([9fcb96f](https://github.com/MustardSeedNetworks/seed/commit/9fcb96fa447e1b8a828de690b27aa7ac4930a012)), closes [#2835](https://github.com/MustardSeedNetworks/seed/issues/2835)


### Miscellaneous

* **deps:** update dependency jsdom to v30.1.0 ([#2837](https://github.com/MustardSeedNetworks/seed/issues/2837)) ([3ebbc51](https://github.com/MustardSeedNetworks/seed/commit/3ebbc51ad1d901d811b1984d2b140bb9b549f492))

## [0.214.86](https://github.com/MustardSeedNetworks/seed/compare/v0.214.85...v0.214.86) (2026-09-23)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.103.1 ([#2824](https://github.com/MustardSeedNetworks/seed/issues/2824)) ([926ef13](https://github.com/MustardSeedNetworks/seed/commit/926ef13c481844db53964403e3c2b8537103c6c2))


### Tests

* **e2e:** first-run discovery over a NIAC veth link ([#2828](https://github.com/MustardSeedNetworks/seed/issues/2828)) ([08179b1](https://github.com/MustardSeedNetworks/seed/commit/08179b1b4885590916f7d375173c2db1540e7e20))

## [0.214.85](https://github.com/MustardSeedNetworks/seed/compare/v0.214.84...v0.214.85) (2026-09-23)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.103.0 ([#2822](https://github.com/MustardSeedNetworks/seed/issues/2822)) ([e89a661](https://github.com/MustardSeedNetworks/seed/commit/e89a661ea4ead4dee5ac437230048baefb96b3c2))
* **deps:** update dependency lucide-react to v1.46.0 ([#2823](https://github.com/MustardSeedNetworks/seed/issues/2823)) ([be25f41](https://github.com/MustardSeedNetworks/seed/commit/be25f4166f1ed11b906bd976a738367154e3b67e))


### Continuous Integration

* adopt the fleet phone-width gate against seed's daemon ([#2820](https://github.com/MustardSeedNetworks/seed/issues/2820)) ([5d75c43](https://github.com/MustardSeedNetworks/seed/commit/5d75c4306a844b54f23ae2bed601b2e53f3a3d72))


### Miscellaneous

* **api:** retire the unconsumed /telemetry/dns/security routes ([#2818](https://github.com/MustardSeedNetworks/seed/issues/2818)) ([8ca5fd0](https://github.com/MustardSeedNetworks/seed/commit/8ca5fd010e7a19c3f88c4ffc3f14d70b158ec525)), closes [#2817](https://github.com/MustardSeedNetworks/seed/issues/2817)
* **deps:** update dependency markdownlint-cli2 to v0.23.3 ([#2815](https://github.com/MustardSeedNetworks/seed/issues/2815)) ([374237d](https://github.com/MustardSeedNetworks/seed/commit/374237d639e12e37dfe42904370dc0d6adf1bb3a))
* **deps:** update frontend toolchain ([#2821](https://github.com/MustardSeedNetworks/seed/issues/2821)) ([845bf89](https://github.com/MustardSeedNetworks/seed/commit/845bf899b00e55fbb9346b0ab4ea286fc98aaff1))

## [0.214.84](https://github.com/MustardSeedNetworks/seed/compare/v0.214.83...v0.214.84) (2026-09-23)


### Tests

* use native macOS WebKit link navigation ([#2811](https://github.com/MustardSeedNetworks/seed/issues/2811)) ([b482e98](https://github.com/MustardSeedNetworks/seed/commit/b482e98d3a58d4ddc5b948377eecf3f60584f533))


### Miscellaneous

* **deps:** update node.js to v26.9.0 ([#2809](https://github.com/MustardSeedNetworks/seed/issues/2809)) ([9112a3e](https://github.com/MustardSeedNetworks/seed/commit/9112a3e3f81297ee3e7418c90cfc76631ff0b70b))

## [0.214.83](https://github.com/MustardSeedNetworks/seed/compare/v0.214.82...v0.214.83) (2026-09-23)


### Miscellaneous

* **deps:** lock file maintenance ([#2743](https://github.com/MustardSeedNetworks/seed/issues/2743)) ([c1372ef](https://github.com/MustardSeedNetworks/seed/commit/c1372efdf04bf3602447796d23154fa2e8594e99))
* **deps:** update dependency @testing-library/dom to v10.4.2 ([#2795](https://github.com/MustardSeedNetworks/seed/issues/2795)) ([218f7f3](https://github.com/MustardSeedNetworks/seed/commit/218f7f31c9f4fbac74cc1d54d92a823f85be74e1))

## [0.214.82](https://github.com/MustardSeedNetworks/seed/compare/v0.214.81...v0.214.82) (2026-09-22)


### Bug Fixes

* **ci:** lock dead-code dependencies ([#2802](https://github.com/MustardSeedNetworks/seed/issues/2802)) ([35bceaa](https://github.com/MustardSeedNetworks/seed/commit/35bceaa61f895a2a7759b6da121b6a344d471b00))
* **deps:** update module modernc.org/sqlite to v1.59.0 ([#2804](https://github.com/MustardSeedNetworks/seed/issues/2804)) ([054446d](https://github.com/MustardSeedNetworks/seed/commit/054446da2ccb6984dc8dac67400f13cfaf24deb4))


### Miscellaneous

* **deps:** update commitlint monorepo to v21.2.3 ([#2803](https://github.com/MustardSeedNetworks/seed/issues/2803)) ([9a919aa](https://github.com/MustardSeedNetworks/seed/commit/9a919aaa757a27b32bbb9a1d0bcc3f5c3d2da0ef))

## [0.214.81](https://github.com/MustardSeedNetworks/seed/compare/v0.214.80...v0.214.81) (2026-09-22)


### Bug Fixes

* **deps:** update module github.com/gopacket/gopacket to v1.7.2 ([#2800](https://github.com/MustardSeedNetworks/seed/issues/2800)) ([5fdf5ef](https://github.com/MustardSeedNetworks/seed/commit/5fdf5efeae9b7b4e627ed477f7dc845e379270c0))


### Miscellaneous

* **deps:** update dependency brace-expansion to v5.0.12 ([#2799](https://github.com/MustardSeedNetworks/seed/issues/2799)) ([460d420](https://github.com/MustardSeedNetworks/seed/commit/460d420534dbf41723567c51c1b6cf813be383bf))

## [0.214.80](https://github.com/MustardSeedNetworks/seed/compare/v0.214.79...v0.214.80) (2026-09-21)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.0.14 ([#2794](https://github.com/MustardSeedNetworks/seed/issues/2794)) ([1fc053b](https://github.com/MustardSeedNetworks/seed/commit/1fc053baf8f35f664d5b7fe55b95ef692b907dae))


### Miscellaneous

* **deps:** update dependency fast-uri to v4.2.1 ([#2797](https://github.com/MustardSeedNetworks/seed/issues/2797)) ([0b49707](https://github.com/MustardSeedNetworks/seed/commit/0b4970789676bccd0affe9a5a007426563021116))

## [0.214.79](https://github.com/MustardSeedNetworks/seed/compare/v0.214.78...v0.214.79) (2026-09-20)


### Bug Fixes

* **api:** supervise the background loops so a panic cannot kill the daemon ([#2792](https://github.com/MustardSeedNetworks/seed/issues/2792)) ([7114c7e](https://github.com/MustardSeedNetworks/seed/commit/7114c7eac31477975f8424341cf2e7fe24e47ec4)), closes [#2748](https://github.com/MustardSeedNetworks/seed/issues/2748)

## [0.214.78](https://github.com/MustardSeedNetworks/seed/compare/v0.214.77...v0.214.78) (2026-09-20)


### Features

* **discovery:** promote SNMP-answering devices to polling targets ([#2789](https://github.com/MustardSeedNetworks/seed/issues/2789)) ([2028296](https://github.com/MustardSeedNetworks/seed/commit/2028296dbdd303a1f8280438aecfdca2e5fde90e))


### Miscellaneous

* **deps:** update dependency js-yaml to v5.4.2 ([#2790](https://github.com/MustardSeedNetworks/seed/issues/2790)) ([b86404a](https://github.com/MustardSeedNetworks/seed/commit/b86404a412fd17a56b4a4a935b24b9ec2482503c))

## [0.214.77](https://github.com/MustardSeedNetworks/seed/compare/v0.214.76...v0.214.77) (2026-09-19)


### Bug Fixes

* **deps:** update dependency tailwind-merge to v3.7.0 ([#2786](https://github.com/MustardSeedNetworks/seed/issues/2786)) ([4a1208f](https://github.com/MustardSeedNetworks/seed/commit/4a1208f8a57ff50fd67d3bdb8cc73cb2dd4e299c))
* **network:** read the netmask and name the interface on every platform ([#2785](https://github.com/MustardSeedNetworks/seed/issues/2785)) ([d48e363](https://github.com/MustardSeedNetworks/seed/commit/d48e363afda47ab7f7d38b1a5c12aa8e17501b2e))
* **ui:** spend Seed's desktop height on its own content ([#2787](https://github.com/MustardSeedNetworks/seed/issues/2787)) ([b51381c](https://github.com/MustardSeedNetworks/seed/commit/b51381c7ace56d4232e594c640ef8632ae7bd17e)), closes [#2709](https://github.com/MustardSeedNetworks/seed/issues/2709)

## [0.214.76](https://github.com/MustardSeedNetworks/seed/compare/v0.214.75...v0.214.76) (2026-09-19)


### Features

* **ui:** preview a Pro feature instead of an empty page behind the gate ([#2779](https://github.com/MustardSeedNetworks/seed/issues/2779)) ([f7dd63b](https://github.com/MustardSeedNetworks/seed/commit/f7dd63b343f2bcd388c7919086ef475cf8546375))
* **ui:** retire the HeaderBar; the rail carries status, interface, theme and account ([#2777](https://github.com/MustardSeedNetworks/seed/issues/2777)) ([3d781dd](https://github.com/MustardSeedNetworks/seed/commit/3d781ddc556e60085f7c1a6476b93ec9ebe1d882))


### Miscellaneous

* **deps:** update dependency @biomejs/biome to v2.5.14 ([#2783](https://github.com/MustardSeedNetworks/seed/issues/2783)) ([6606691](https://github.com/MustardSeedNetworks/seed/commit/66066915f4d129f6b93e0eb6e8bdbf12a320118f))

## [0.214.75](https://github.com/MustardSeedNetworks/seed/compare/v0.214.74...v0.214.75) (2026-09-19)


### Bug Fixes

* **deps:** update dependency react-hook-form to v7.88.0 ([#2781](https://github.com/MustardSeedNetworks/seed/issues/2781)) ([239b735](https://github.com/MustardSeedNetworks/seed/commit/239b73579b5bdaa44f11cac6b4c06cdc080e3ea7))

## [0.214.74](https://github.com/MustardSeedNetworks/seed/compare/v0.214.73...v0.214.74) (2026-09-18)


### Bug Fixes

* **shutdown:** drain HTTP before tearing down services ([#2748](https://github.com/MustardSeedNetworks/seed/issues/2748)) ([#2778](https://github.com/MustardSeedNetworks/seed/issues/2778)) ([13a3ad6](https://github.com/MustardSeedNetworks/seed/commit/13a3ad612a0348fc6a42dca612086dbc316d1b60))


### Miscellaneous

* **deps:** update dependency @babel/core to v8.0.5 ([#2758](https://github.com/MustardSeedNetworks/seed/issues/2758)) ([f6ff7f7](https://github.com/MustardSeedNetworks/seed/commit/f6ff7f7c3cfe74a6987dab7f141f0293819932a8))

## [0.214.73](https://github.com/MustardSeedNetworks/seed/compare/v0.214.72...v0.214.73) (2026-09-18)


### Features

* **cli:** take the single-instance lock in serve and refuse daemon-owned CLI writes ([#2774](https://github.com/MustardSeedNetworks/seed/issues/2774)) ([780acff](https://github.com/MustardSeedNetworks/seed/commit/780acff3870979ee6c6a123c1e98e3145b5f4018))


### Miscellaneous

* **deps:** update dependency fast-uri to v4.1.5 ([#2775](https://github.com/MustardSeedNetworks/seed/issues/2775)) ([92a0d56](https://github.com/MustardSeedNetworks/seed/commit/92a0d56a8af88222c267e75acc257b19b4f267b9))

## [0.214.72](https://github.com/MustardSeedNetworks/seed/compare/v0.214.71...v0.214.72) (2026-09-18)


### Bug Fixes

* **config:** replace the config atomically instead of truncating it ([#2771](https://github.com/MustardSeedNetworks/seed/issues/2771)) ([1cc5e5f](https://github.com/MustardSeedNetworks/seed/commit/1cc5e5f92809b4cb75151e0ee3bde840a5fc331c))
* **ui:** fit the neighbour and Bonjour card tables to their card ([#2770](https://github.com/MustardSeedNetworks/seed/issues/2770)) ([96307a9](https://github.com/MustardSeedNetworks/seed/commit/96307a94119188a4a3ef115a5958958b74b32a40))

## [0.214.71](https://github.com/MustardSeedNetworks/seed/compare/v0.214.70...v0.214.71) (2026-09-18)


### Bug Fixes

* **network:** scope the DNS resolvers to the active interface (D-SEED-19) ([#2760](https://github.com/MustardSeedNetworks/seed/issues/2760)) ([b62a15e](https://github.com/MustardSeedNetworks/seed/commit/b62a15e3a032b9d5197c2c65c5f7b150c8708f54))


### Code Refactoring

* **ui:** drop the article from the product name (UI-SEED-9) ([#2763](https://github.com/MustardSeedNetworks/seed/issues/2763)) ([79f4120](https://github.com/MustardSeedNetworks/seed/commit/79f412096b3e16d325a19beca5f58fb259cef1e8))

## [0.214.70](https://github.com/MustardSeedNetworks/seed/compare/v0.214.69...v0.214.70) (2026-09-18)


### Features

* **discovery:** learn target networks from SNMP routing data (D-SEED-22) ([#2766](https://github.com/MustardSeedNetworks/seed/issues/2766)) ([6921c62](https://github.com/MustardSeedNetworks/seed/commit/6921c6285fc4cb4aa7d3fbed0556a90fa649ace2))


### Code Refactoring

* **ui:** rename the eight lowercase component files to PascalCase ([#2762](https://github.com/MustardSeedNetworks/seed/issues/2762)) ([0885b47](https://github.com/MustardSeedNetworks/seed/commit/0885b47c81ac6a23d5c648c51d649b860b16bf40))

## [0.214.69](https://github.com/MustardSeedNetworks/seed/compare/v0.214.68...v0.214.69) (2026-09-17)


### Bug Fixes

* **ci:** only arm the release PR when it still describes main ([#2756](https://github.com/MustardSeedNetworks/seed/issues/2756)) ([aa0f8ac](https://github.com/MustardSeedNetworks/seed/commit/aa0f8ace4700e0c64ac122e2b88f7b2067363907)), closes [#2755](https://github.com/MustardSeedNetworks/seed/issues/2755)
* **ui:** derive nav labels, breadcrumb and title from the route table ([#2645](https://github.com/MustardSeedNetworks/seed/issues/2645)) ([#2746](https://github.com/MustardSeedNetworks/seed/issues/2746)) ([631a071](https://github.com/MustardSeedNetworks/seed/commit/631a07171931d702f405ed68a9dc213009029b66))
* **ui:** move the run control off the figures at phone width ([#2646](https://github.com/MustardSeedNetworks/seed/issues/2646)) ([#2754](https://github.com/MustardSeedNetworks/seed/issues/2754)) ([5be49eb](https://github.com/MustardSeedNetworks/seed/commit/5be49eb2f07b071e3b883c866a81e1f55a73d7ad))

## [0.214.68](https://github.com/MustardSeedNetworks/seed/compare/v0.214.67...v0.214.68) (2026-09-17)


### Bug Fixes

* **network:** scope the gateway to the active interface and derive the band from it ([#2742](https://github.com/MustardSeedNetworks/seed/issues/2742)) ([934f14d](https://github.com/MustardSeedNetworks/seed/commit/934f14d8c422230d3cb39dba59297eb79a6facb8))

## [0.214.67](https://github.com/MustardSeedNetworks/seed/compare/v0.214.66...v0.214.67) (2026-09-17)


### Continuous Integration

* **e2e:** derive the Playwright guard version from the container image ([#2734](https://github.com/MustardSeedNetworks/seed/issues/2734)) ([492bde6](https://github.com/MustardSeedNetworks/seed/commit/492bde62efa5539c07a9ba2e523201c5384afeac))

## [0.214.66](https://github.com/MustardSeedNetworks/seed/compare/v0.214.65...v0.214.66) (2026-09-17)


### Bug Fixes

* **deps:** update frontend toolchain ([#2727](https://github.com/MustardSeedNetworks/seed/issues/2727)) ([02ad332](https://github.com/MustardSeedNetworks/seed/commit/02ad3327a99657e55ad3c37305fd1f029241bd18))


### Miscellaneous

* **ui:** drop jszip, which nothing imports ([#2733](https://github.com/MustardSeedNetworks/seed/issues/2733)) ([48fa7da](https://github.com/MustardSeedNetworks/seed/commit/48fa7da9a378c42a099f10c31c2b4490db51ce1c))

## [0.214.65](https://github.com/MustardSeedNetworks/seed/compare/v0.214.64...v0.214.65) (2026-09-17)


### Bug Fixes

* **ui:** pass company and year into the footer's interpolated copy ([#2721](https://github.com/MustardSeedNetworks/seed/issues/2721)) ([2ad63c7](https://github.com/MustardSeedNetworks/seed/commit/2ad63c729f5db0a856685d4a3ad25e8fe8190b36)), closes [#2644](https://github.com/MustardSeedNetworks/seed/issues/2644)


### Miscellaneous

* **deps:** lock file maintenance ([#2711](https://github.com/MustardSeedNetworks/seed/issues/2711)) ([93cc07e](https://github.com/MustardSeedNetworks/seed/commit/93cc07ecb5c142451f6f82eff5b5519692b81e89))

## [0.214.64](https://github.com/MustardSeedNetworks/seed/compare/v0.214.63...v0.214.64) (2026-09-17)


### Features

* **setup:** offer an SNMP read community at first run ([#2723](https://github.com/MustardSeedNetworks/seed/issues/2723)) ([e389aa8](https://github.com/MustardSeedNetworks/seed/commit/e389aa8b84f5efa7e3aee073917f6d1839f93287)), closes [#2722](https://github.com/MustardSeedNetworks/seed/issues/2722)
* **ui:** draw the topology page's network map ([#2726](https://github.com/MustardSeedNetworks/seed/issues/2726)) ([6b1ffcf](https://github.com/MustardSeedNetworks/seed/commit/6b1ffcfa7d63545a94fb197958ff1cd93e2ac8fb))

## [0.214.63](https://github.com/MustardSeedNetworks/seed/compare/v0.214.62...v0.214.63) (2026-09-17)


### Bug Fixes

* **auth-ui:** stop the login screen claiming an expiry that never happened ([#2717](https://github.com/MustardSeedNetworks/seed/issues/2717)) ([cdbee2d](https://github.com/MustardSeedNetworks/seed/commit/cdbee2dfa04777397149848b76847f120b5bff58))
* **auth:** stop the CSRF token endpoint invalidating the session's other tabs ([#2718](https://github.com/MustardSeedNetworks/seed/issues/2718)) ([f4ea68e](https://github.com/MustardSeedNetworks/seed/commit/f4ea68e756b11046742a7437961da9f292deaa78))

## [0.214.62](https://github.com/MustardSeedNetworks/seed/compare/v0.214.61...v0.214.62) (2026-09-17)


### Bug Fixes

* **deps:** update module github.com/go-webauthn/webauthn to v0.18.1 ([#2715](https://github.com/MustardSeedNetworks/seed/issues/2715)) ([2738a8d](https://github.com/MustardSeedNetworks/seed/commit/2738a8d19eb30eef0b51097cdd52dcc140bb85ef))
* **ui:** give the MFA card two styled, separated buttons ([#2714](https://github.com/MustardSeedNetworks/seed/issues/2714)) ([db25f43](https://github.com/MustardSeedNetworks/seed/commit/db25f436242d355fbd1e1d4eb26374398158027c)), closes [#2641](https://github.com/MustardSeedNetworks/seed/issues/2641)

## [0.214.61](https://github.com/MustardSeedNetworks/seed/compare/v0.214.60...v0.214.61) (2026-09-17)


### Bug Fixes

* **deps:** update dependency valibot to v1.5.0 ([#2697](https://github.com/MustardSeedNetworks/seed/issues/2697)) ([8006587](https://github.com/MustardSeedNetworks/seed/commit/8006587789e5ce450d3d9f3fc1805a9a26bd18e3))


### Miscellaneous

* **deps:** lock file maintenance ([#2663](https://github.com/MustardSeedNetworks/seed/issues/2663)) ([89b4f42](https://github.com/MustardSeedNetworks/seed/commit/89b4f42324c9a907d73d3b49483e3a331a4447a0))

## [0.214.60](https://github.com/MustardSeedNetworks/seed/compare/v0.214.59...v0.214.60) (2026-09-17)


### Bug Fixes

* **api:** send the licence feature catalogue to the UI ([#2703](https://github.com/MustardSeedNetworks/seed/issues/2703)) ([725f43a](https://github.com/MustardSeedNetworks/seed/commit/725f43a5f3df77dadd60cafe48cfb7283ac79eb7))
* **discovery:** trace the path without a raw socket ([#2706](https://github.com/MustardSeedNetworks/seed/issues/2706)) ([9aca748](https://github.com/MustardSeedNetworks/seed/commit/9aca748d2ed82d9772f888fe88474c5f93b17a45)), closes [#2689](https://github.com/MustardSeedNetworks/seed/issues/2689)

## [0.214.59](https://github.com/MustardSeedNetworks/seed/compare/v0.214.58...v0.214.59) (2026-09-16)


### Bug Fixes

* **ui:** adopt the corrected canonical theme ([#2701](https://github.com/MustardSeedNetworks/seed/issues/2701)) ([413eafc](https://github.com/MustardSeedNetworks/seed/commit/413eafc9165e144775d9b21d8826ca636fa4b9e9))
* **ui:** complete contextual help and keyboard tooltips ([#2684](https://github.com/MustardSeedNetworks/seed/issues/2684)) ([9b44914](https://github.com/MustardSeedNetworks/seed/commit/9b449142d8f62cbb17226addee0d782dbab42267))

## [0.214.58](https://github.com/MustardSeedNetworks/seed/compare/v0.214.57...v0.214.58) (2026-09-16)


### Bug Fixes

* **discovery:** scan the network by default on a fresh install ([#2693](https://github.com/MustardSeedNetworks/seed/issues/2693)) ([13c20f6](https://github.com/MustardSeedNetworks/seed/commit/13c20f6f62d9e5d98c40025956d38af4f0384a12))


### Miscellaneous

* **deps:** update module golang.org/x/vuln to v1.8.0 ([#2675](https://github.com/MustardSeedNetworks/seed/issues/2675)) ([3458099](https://github.com/MustardSeedNetworks/seed/commit/34580990338a9e2c893409b73e42c7a4d48dc888))

## [0.214.57](https://github.com/MustardSeedNetworks/seed/compare/v0.214.56...v0.214.57) (2026-09-16)


### Bug Fixes

* **wifi:** preserve macOS hidden connection details ([#2681](https://github.com/MustardSeedNetworks/seed/issues/2681)) ([648806a](https://github.com/MustardSeedNetworks/seed/commit/648806a8629078e14dff5f4fcf832a295926a4ee))

## [0.214.56](https://github.com/MustardSeedNetworks/seed/compare/v0.214.55...v0.214.56) (2026-09-16)


### Tests

* **database:** fix the open-hour history query fixture ([#2679](https://github.com/MustardSeedNetworks/seed/issues/2679)) ([a61d89f](https://github.com/MustardSeedNetworks/seed/commit/a61d89fe9df07f0dae1436236136bd7e849f320a))
* **database:** observe the queued writer instead of sleeping past it ([#2668](https://github.com/MustardSeedNetworks/seed/issues/2668)) ([e597707](https://github.com/MustardSeedNetworks/seed/commit/e59770740a278e5f69a2ef61640d198d8a7f2372))

## [0.214.55](https://github.com/MustardSeedNetworks/seed/compare/v0.214.54...v0.214.55) (2026-09-15)


### Bug Fixes

* **deploy:** delete the hand-rolled systemd installer and point CONTRIBUTING at the package ([#2673](https://github.com/MustardSeedNetworks/seed/issues/2673)) ([b1778d7](https://github.com/MustardSeedNetworks/seed/commit/b1778d7bc52a05afc6e52fa0b086c3c4bccb8934))
* **deps:** update module golang.org/x/net to v0.59.0 ([#2665](https://github.com/MustardSeedNetworks/seed/issues/2665)) ([89edbbe](https://github.com/MustardSeedNetworks/seed/commit/89edbbeff5db7e3ed7429861ff3289b0389f3692))

## [0.214.54](https://github.com/MustardSeedNetworks/seed/compare/v0.214.53...v0.214.54) (2026-09-15)


### Bug Fixes

* **deps:** update go dependencies ([#2662](https://github.com/MustardSeedNetworks/seed/issues/2662)) ([61734c8](https://github.com/MustardSeedNetworks/seed/commit/61734c8690b0d9dd4976f9fffb2b8c7dd2da7522))
* **ui:** re-mint the CSRF token after a refresh, so a retry is not a logout ([#2661](https://github.com/MustardSeedNetworks/seed/issues/2661)) ([3bc335e](https://github.com/MustardSeedNetworks/seed/commit/3bc335e3708f9b1566b5cccd01802b20360ce6a7)), closes [#2633](https://github.com/MustardSeedNetworks/seed/issues/2633)

## [0.214.53](https://github.com/MustardSeedNetworks/seed/compare/v0.214.52...v0.214.53) (2026-09-15)


### Bug Fixes

* **ci:** the release contract pins version SHAPE, not literal values ([#2653](https://github.com/MustardSeedNetworks/seed/issues/2653)) ([10407a8](https://github.com/MustardSeedNetworks/seed/commit/10407a8197a80be2270e5f0ec9bfd77d802642d1)), closes [#2622](https://github.com/MustardSeedNetworks/seed/issues/2622)

## [0.214.52](https://github.com/MustardSeedNetworks/seed/compare/v0.214.51...v0.214.52) (2026-09-15)


### Bug Fixes

* **auth:** stop the SSO role gate trusting a client-supplied header ([#2649](https://github.com/MustardSeedNetworks/seed/issues/2649)) ([aa9333b](https://github.com/MustardSeedNetworks/seed/commit/aa9333b31e6d7ac64b9a15513df61986b5d9613b))

## [0.214.51](https://github.com/MustardSeedNetworks/seed/compare/v0.214.50...v0.214.51) (2026-09-15)


### Features

* **history:** bounded read surface over the tiered rollups ([#175](https://github.com/MustardSeedNetworks/seed/issues/175)) ([#2624](https://github.com/MustardSeedNetworks/seed/issues/2624)) ([f462b27](https://github.com/MustardSeedNetworks/seed/commit/f462b27555fa0c626859db54c8f079ddabcf9a51))

## [0.214.50](https://github.com/MustardSeedNetworks/seed/compare/v0.214.49...v0.214.50) (2026-09-15)


### Features

* **alerts:** configure the webhook receiver in Settings, with a vault-backed secret ([#2621](https://github.com/MustardSeedNetworks/seed/issues/2621)) ([5515b30](https://github.com/MustardSeedNetworks/seed/commit/5515b30452c74b754c69891863dbd5b77fac0252))


### Miscellaneous

* **deps:** lock file maintenance ([#2619](https://github.com/MustardSeedNetworks/seed/issues/2619)) ([27ea136](https://github.com/MustardSeedNetworks/seed/commit/27ea136e2ab6271bf95f977bac792d34fc795120))

## [0.214.49](https://github.com/MustardSeedNetworks/seed/compare/v0.214.48...v0.214.49) (2026-09-15)


### Performance Improvements

* **test:** migrate the test database once per package, not once per test ([#2615](https://github.com/MustardSeedNetworks/seed/issues/2615)) ([d6f0a12](https://github.com/MustardSeedNetworks/seed/commit/d6f0a12810643bd447de743a86d60a27be463ac2)), closes [#2614](https://github.com/MustardSeedNetworks/seed/issues/2614)


### Documentation

* **adr:** demote ADR-0013 Bluetooth live-scan capture to Proposed ([#2617](https://github.com/MustardSeedNetworks/seed/issues/2617)) ([08519b3](https://github.com/MustardSeedNetworks/seed/commit/08519b34fa8ed385693074c68bfc1eb2baeb9cbe)), closes [#2616](https://github.com/MustardSeedNetworks/seed/issues/2616)

## [0.214.48](https://github.com/MustardSeedNetworks/seed/compare/v0.214.47...v0.214.48) (2026-09-15)


### Bug Fixes

* **topology:** classify a node by its role, not by its vendor ([#2610](https://github.com/MustardSeedNetworks/seed/issues/2610)) ([d7c4ddc](https://github.com/MustardSeedNetworks/seed/commit/d7c4ddcdc7ef30df861de52ef9a9f2b6a48d66c3))


### Documentation

* **adr:** record the foundation move, Survey's removal and the 0007→0018 supersession; repair the index ([#2613](https://github.com/MustardSeedNetworks/seed/issues/2613)) ([d33cbeb](https://github.com/MustardSeedNetworks/seed/commit/d33cbeb1591ef962d29dcc5f27d328ae5702ca09)), closes [#2612](https://github.com/MustardSeedNetworks/seed/issues/2612)


### Miscellaneous

* **deps:** lock file maintenance ([#2585](https://github.com/MustardSeedNetworks/seed/issues/2585)) ([d1f6412](https://github.com/MustardSeedNetworks/seed/commit/d1f6412fe803fa8787b68c47ed42737a48d65af9))
* **deps:** lock file maintenance ([#2609](https://github.com/MustardSeedNetworks/seed/issues/2609)) ([a883712](https://github.com/MustardSeedNetworks/seed/commit/a883712d43d93baa404f5a13d264b32ba9fd945e))

## [0.214.47](https://github.com/MustardSeedNetworks/seed/compare/v0.214.46...v0.214.47) (2026-09-15)


### Features

* **alerts:** record each webhook delivery's outcome on the alert it was for ([#2606](https://github.com/MustardSeedNetworks/seed/issues/2606)) ([fc52401](https://github.com/MustardSeedNetworks/seed/commit/fc52401291ce1d4ce24f3fd007261d070ad42495))


### Miscellaneous

* **deps:** update module mvdan.cc/gofumpt to v0.12.0 ([#2607](https://github.com/MustardSeedNetworks/seed/issues/2607)) ([a83f47e](https://github.com/MustardSeedNetworks/seed/commit/a83f47e5c761f86ef7997f7ab79d608819f74b8d))

## [0.214.46](https://github.com/MustardSeedNetworks/seed/compare/v0.214.45...v0.214.46) (2026-09-14)


### Features

* **alerts:** name the alert that probably caused another one ([#2601](https://github.com/MustardSeedNetworks/seed/issues/2601)) ([1306069](https://github.com/MustardSeedNetworks/seed/commit/1306069bd247e155e07838c0d2e4181130e36c36))


### Bug Fixes

* **topology:** name the local end of every edge from the node's if_table ([#2603](https://github.com/MustardSeedNetworks/seed/issues/2603)) ([3cfe344](https://github.com/MustardSeedNetworks/seed/commit/3cfe3442bdbb9235d9cd9427535f227895eda703)), closes [#2455](https://github.com/MustardSeedNetworks/seed/issues/2455)

## [0.214.45](https://github.com/MustardSeedNetworks/seed/compare/v0.214.44...v0.214.45) (2026-09-14)


### Features

* **alerts:** signed outbound alert webhook with bounded retry ([#2599](https://github.com/MustardSeedNetworks/seed/issues/2599)) ([e00b478](https://github.com/MustardSeedNetworks/seed/commit/e00b47837aa2aff62fb1a340ce4dcf48436320a0))


### Continuous Integration

* **release:** arm the release PR only after two merged PRs ([#2598](https://github.com/MustardSeedNetworks/seed/issues/2598)) ([0e11399](https://github.com/MustardSeedNetworks/seed/commit/0e11399759998aac184d710c16c21a573ace0062)), closes [#2597](https://github.com/MustardSeedNetworks/seed/issues/2597)

## [0.214.44](https://github.com/MustardSeedNetworks/seed/compare/v0.214.43...v0.214.44) (2026-09-14)


### Miscellaneous

* **deps:** update dependency @rolldown/plugin-babel to v0.2.4 ([#2594](https://github.com/MustardSeedNetworks/seed/issues/2594)) ([283baec](https://github.com/MustardSeedNetworks/seed/commit/283baecffc5e8d2a1949566546bb481d9a181b54))

## [0.214.43](https://github.com/MustardSeedNetworks/seed/compare/v0.214.42...v0.214.43) (2026-09-13)


### Miscellaneous

* **deps:** update dependency lint-staged to v17.5.1 ([#2592](https://github.com/MustardSeedNetworks/seed/issues/2592)) ([2f92f35](https://github.com/MustardSeedNetworks/seed/commit/2f92f35997043ab3d65fc4f2769ad1517ae046f0))

## [0.214.42](https://github.com/MustardSeedNetworks/seed/compare/v0.214.41...v0.214.42) (2026-09-12)


### Bug Fixes

* **deps:** update dependency wouter to v3.11.0 ([#2588](https://github.com/MustardSeedNetworks/seed/issues/2588)) ([30a11b2](https://github.com/MustardSeedNetworks/seed/commit/30a11b22f937dfb302c418ced7ba324249bd405a))


### Tests

* **routing:** pin the NIAC replay contract to real emitted OIDs ([#2586](https://github.com/MustardSeedNetworks/seed/issues/2586)) ([e63680c](https://github.com/MustardSeedNetworks/seed/commit/e63680cc736a7d1115be1d837ece74c39a4c9787))

## [0.214.41](https://github.com/MustardSeedNetworks/seed/compare/v0.214.40...v0.214.41) (2026-09-11)


### Bug Fixes

* **deps:** update dependency i18next to v26.4.2 ([#2581](https://github.com/MustardSeedNetworks/seed/issues/2581)) ([cb195f8](https://github.com/MustardSeedNetworks/seed/commit/cb195f81140ad2624bc8ecd8f0b2dcd280d0c0b9))
* **deps:** update module github.com/go-playground/validator/v10 to v10.30.4 ([#2582](https://github.com/MustardSeedNetworks/seed/issues/2582)) ([712330b](https://github.com/MustardSeedNetworks/seed/commit/712330b6c21302c23b7b84f532abf1e78824bc3d))


### Miscellaneous

* **deps:** lock file maintenance ([#2583](https://github.com/MustardSeedNetworks/seed/issues/2583)) ([6c64278](https://github.com/MustardSeedNetworks/seed/commit/6c642782e7b7e20ab14c1fe5e8cd6dc5d42abe86))

## [0.214.40](https://github.com/MustardSeedNetworks/seed/compare/v0.214.39...v0.214.40) (2026-09-10)


### Miscellaneous

* **deps:** update dependency postcss to v8.5.28 ([#2579](https://github.com/MustardSeedNetworks/seed/issues/2579)) ([e11d5af](https://github.com/MustardSeedNetworks/seed/commit/e11d5afee2c324b1fc8ebd64ecea445dc23dbdd0))

## [0.214.39](https://github.com/MustardSeedNetworks/seed/compare/v0.214.38...v0.214.39) (2026-09-10)


### Bug Fixes

* **topology:** draw switch-to-endpoint links from the forwarding database ([#2575](https://github.com/MustardSeedNetworks/seed/issues/2575)) ([45b41bc](https://github.com/MustardSeedNetworks/seed/commit/45b41bc7fb1aaedb0968135665d2b66ca5baabfa))


### Miscellaneous

* **deps:** lock file maintenance ([#2578](https://github.com/MustardSeedNetworks/seed/issues/2578)) ([0284b19](https://github.com/MustardSeedNetworks/seed/commit/0284b1997e0f0a2639274fa50935fe1630c8b5f9))

## [0.214.38](https://github.com/MustardSeedNetworks/seed/compare/v0.214.37...v0.214.38) (2026-09-10)


### Bug Fixes

* **database:** serialise every write on one SQLite connection ([#2571](https://github.com/MustardSeedNetworks/seed/issues/2571)) ([42a4c3a](https://github.com/MustardSeedNetworks/seed/commit/42a4c3a2436f853c8eb969985313ef5a20d887b3))


### Miscellaneous

* **deps:** lock file maintenance ([#2572](https://github.com/MustardSeedNetworks/seed/issues/2572)) ([183b1fc](https://github.com/MustardSeedNetworks/seed/commit/183b1fc7069a37cc270e99e8aff149ee09698ceb))

## [0.214.37](https://github.com/MustardSeedNetworks/seed/compare/v0.214.36...v0.214.37) (2026-09-09)


### Code Refactoring

* **snmp:** retire config credentials and use the canonical vault (S3-2 slice 2) ([#2568](https://github.com/MustardSeedNetworks/seed/issues/2568)) ([34c8985](https://github.com/MustardSeedNetworks/seed/commit/34c89856de8f3c67d26ce07d678c4913513b7093))


### Miscellaneous

* **api:** retire the legacy /security/bluetooth/* REST routes ([#2565](https://github.com/MustardSeedNetworks/seed/issues/2565)) ([95f7f3f](https://github.com/MustardSeedNetworks/seed/commit/95f7f3f5b99a4eaf9074bb1250626ac626d657f2))
* **deps:** lock file maintenance ([#2569](https://github.com/MustardSeedNetworks/seed/issues/2569)) ([925591f](https://github.com/MustardSeedNetworks/seed/commit/925591f0289a22107864ee3636139c5ccb1232c5))

## [0.214.36](https://github.com/MustardSeedNetworks/seed/compare/v0.214.35...v0.214.36) (2026-09-09)


### Miscellaneous

* **deps:** lock file maintenance ([#2562](https://github.com/MustardSeedNetworks/seed/issues/2562)) ([522d125](https://github.com/MustardSeedNetworks/seed/commit/522d1253c770124c702212e5c1f42540ba194ca6))

## [0.214.35](https://github.com/MustardSeedNetworks/seed/compare/v0.214.34...v0.214.35) (2026-09-09)


### Bug Fixes

* **auth:** let a personal access token survive the middleware chain ([#2556](https://github.com/MustardSeedNetworks/seed/issues/2556)) ([175f381](https://github.com/MustardSeedNetworks/seed/commit/175f3813ce93b391513f4bab5fe755a8ffe93f4b)), closes [#2450](https://github.com/MustardSeedNetworks/seed/issues/2450)

## [0.214.34](https://github.com/MustardSeedNetworks/seed/compare/v0.214.33...v0.214.34) (2026-09-09)


### Miscellaneous

* **api:** delete two orphan surfaces and record a disposition for the rest ([#2554](https://github.com/MustardSeedNetworks/seed/issues/2554)) ([57ccd0e](https://github.com/MustardSeedNetworks/seed/commit/57ccd0e347bd6e04be408f4da9d7666447dee7ba))

## [0.214.33](https://github.com/MustardSeedNetworks/seed/compare/v0.214.32...v0.214.33) (2026-09-09)


### Code Refactoring

* split handlers_network.go and auth.go by concern (S3-3) ([#2549](https://github.com/MustardSeedNetworks/seed/issues/2549)) ([5e59cbd](https://github.com/MustardSeedNetworks/seed/commit/5e59cbdd236e01e3caca87f3a4381549ef021b18))

## [0.214.32](https://github.com/MustardSeedNetworks/seed/compare/v0.214.31...v0.214.32) (2026-09-09)


### Features

* **discovery:** resolve SNMP credentials from the vault, scoped to one client ([#2546](https://github.com/MustardSeedNetworks/seed/issues/2546)) ([74e5f82](https://github.com/MustardSeedNetworks/seed/commit/74e5f8280471c56065f7c8de834dc83f66d6e225))

## [0.214.31](https://github.com/MustardSeedNetworks/seed/compare/v0.214.30...v0.214.31) (2026-09-09)


### Miscellaneous

* **deps:** lock file maintenance ([#2544](https://github.com/MustardSeedNetworks/seed/issues/2544)) ([27e41df](https://github.com/MustardSeedNetworks/seed/commit/27e41dfde7f35b62ef7654fc37314c89e936cce0))

## [0.214.30](https://github.com/MustardSeedNetworks/seed/compare/v0.214.29...v0.214.30) (2026-09-09)


### Bug Fixes

* **discovery:** an unresolved IPv6 neighbour is not a device ([#2540](https://github.com/MustardSeedNetworks/seed/issues/2540)) ([5c65581](https://github.com/MustardSeedNetworks/seed/commit/5c6558191e569e05694594f2a25574a9daa8beed)), closes [#2337](https://github.com/MustardSeedNetworks/seed/issues/2337)

## [0.214.29](https://github.com/MustardSeedNetworks/seed/compare/v0.214.28...v0.214.29) (2026-09-08)


### Miscellaneous

* **deps:** lock file maintenance ([#2537](https://github.com/MustardSeedNetworks/seed/issues/2537)) ([bf44ab4](https://github.com/MustardSeedNetworks/seed/commit/bf44ab47684838cbfc64ff8c594bdb9f3808fcdd))

## [0.214.28](https://github.com/MustardSeedNetworks/seed/compare/v0.214.27...v0.214.28) (2026-09-08)


### Bug Fixes

* **ui:** read the wire, not a hand-typed mirror of it ([#2532](https://github.com/MustardSeedNetworks/seed/issues/2532)) ([56eb3c4](https://github.com/MustardSeedNetworks/seed/commit/56eb3c438a8a769652df7ea04aa12840dea4889a))

## [0.214.27](https://github.com/MustardSeedNetworks/seed/compare/v0.214.26...v0.214.27) (2026-09-08)


### Bug Fixes

* **netif:** read macOS link speed from the kernel and cache detection between polls ([#2531](https://github.com/MustardSeedNetworks/seed/issues/2531)) ([8c1b372](https://github.com/MustardSeedNetworks/seed/commit/8c1b372cc508d1abbec7e2f4b8a4293b36e68c57)), closes [#2520](https://github.com/MustardSeedNetworks/seed/issues/2520)


### Miscellaneous

* **deps:** lock file maintenance ([#2529](https://github.com/MustardSeedNetworks/seed/issues/2529)) ([1be1cb4](https://github.com/MustardSeedNetworks/seed/commit/1be1cb4cd0d2bfe73adef714e1a211b36f23b103))

## [0.214.26](https://github.com/MustardSeedNetworks/seed/compare/v0.214.25...v0.214.26) (2026-09-08)


### Tests

* **e2e:** keep the failing attempt's trace in auth-complete ([#2519](https://github.com/MustardSeedNetworks/seed/issues/2519)) ([eb8dcc9](https://github.com/MustardSeedNetworks/seed/commit/eb8dcc9705007f0d2cf8591ea614202bc990e1ee))

## [0.214.25](https://github.com/MustardSeedNetworks/seed/compare/v0.214.24...v0.214.25) (2026-09-08)


### Bug Fixes

* **deps:** update go dependencies ([#2516](https://github.com/MustardSeedNetworks/seed/issues/2516)) ([7227453](https://github.com/MustardSeedNetworks/seed/commit/7227453b377bef5248543226bac4ad3b597718a1))

## [0.214.24](https://github.com/MustardSeedNetworks/seed/compare/v0.214.23...v0.214.24) (2026-09-08)


### Bug Fixes

* **ui:** stop every client log batch being rejected 400 and retried forever ([#2514](https://github.com/MustardSeedNetworks/seed/issues/2514)) ([d25726b](https://github.com/MustardSeedNetworks/seed/commit/d25726bd09f3845feaecb06d16ab39bf5006a530))

## [0.214.23](https://github.com/MustardSeedNetworks/seed/compare/v0.214.22...v0.214.23) (2026-09-08)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.0.13 ([#2508](https://github.com/MustardSeedNetworks/seed/issues/2508)) ([4e1152a](https://github.com/MustardSeedNetworks/seed/commit/4e1152aae84cba0e348eb9a7be9fcd3f31dee97e))
* **i18n:** spell it Wi-Fi everywhere, and guard the spelling ([#2510](https://github.com/MustardSeedNetworks/seed/issues/2510)) ([446562d](https://github.com/MustardSeedNetworks/seed/commit/446562d57f682036ae0d443c1d7ba4d5b53868ac)), closes [#2296](https://github.com/MustardSeedNetworks/seed/issues/2296)
* **test:** stop the detection suite forking, and make run-e2e.sh reap its own process group ([#2509](https://github.com/MustardSeedNetworks/seed/issues/2509)) ([cb59bac](https://github.com/MustardSeedNetworks/seed/commit/cb59baca0d2caf6ab402a721171acad10d92d011))


### Miscellaneous

* **deps:** update dependency lint-staged to v17.5.0 ([#2512](https://github.com/MustardSeedNetworks/seed/issues/2512)) ([ec104b1](https://github.com/MustardSeedNetworks/seed/commit/ec104b1fa3b34578bd4fab88d74fe3322d8479f0))
* settle the 2026-09-07 audit bookkeeping ([#2506](https://github.com/MustardSeedNetworks/seed/issues/2506)) ([260e498](https://github.com/MustardSeedNetworks/seed/commit/260e4980cb7089ed6bfbdd883c6a23860e60a076)), closes [#2505](https://github.com/MustardSeedNetworks/seed/issues/2505)

## [0.214.22](https://github.com/MustardSeedNetworks/seed/compare/v0.214.21...v0.214.22) (2026-09-08)


### Tests

* **ui:** assert settings-section copy as a property, and gate the shapes the shared i18n check cannot see ([#2503](https://github.com/MustardSeedNetworks/seed/issues/2503)) ([6b49ddd](https://github.com/MustardSeedNetworks/seed/commit/6b49ddd69dede7b1f8ae42a573d70fefb41c3569)), closes [#2502](https://github.com/MustardSeedNetworks/seed/issues/2502) [#2497](https://github.com/MustardSeedNetworks/seed/issues/2497)

## [0.214.21](https://github.com/MustardSeedNetworks/seed/compare/v0.214.20...v0.214.21) (2026-09-08)


### Miscellaneous

* **deps:** update mustardseednetworks/.github action to v1.12.0 ([#2498](https://github.com/MustardSeedNetworks/seed/issues/2498)) ([e2845c4](https://github.com/MustardSeedNetworks/seed/commit/e2845c4b57a7b946332921b801c984ffa8f3b587))

## [0.214.20](https://github.com/MustardSeedNetworks/seed/compare/v0.214.19...v0.214.20) (2026-09-08)


### Bug Fixes

* **ui:** the eight remaining pages rendered English under es, and their suites could not see it ([#2496](https://github.com/MustardSeedNetworks/seed/issues/2496)) ([5688076](https://github.com/MustardSeedNetworks/seed/commit/56880761c804bd2cea76944c007c962ede450dc0))


### Miscellaneous

* **deps:** lock file maintenance ([#2499](https://github.com/MustardSeedNetworks/seed/issues/2499)) ([4cad5cf](https://github.com/MustardSeedNetworks/seed/commit/4cad5cf8e1701790bd0722eae0b7b11c07214a56))

## [0.214.19](https://github.com/MustardSeedNetworks/seed/compare/v0.214.18...v0.214.19) (2026-09-07)


### Bug Fixes

* **ui:** the topology, alerts and polling targets pages rendered English under es ([#2492](https://github.com/MustardSeedNetworks/seed/issues/2492)) ([e4ba725](https://github.com/MustardSeedNetworks/seed/commit/e4ba7255a44fdedca634633f037ecd8af1ecf1f6))

## [0.214.18](https://github.com/MustardSeedNetworks/seed/compare/v0.214.17...v0.214.18) (2026-09-07)


### Miscellaneous

* **deps:** lock file maintenance ([#2488](https://github.com/MustardSeedNetworks/seed/issues/2488)) ([50de8bb](https://github.com/MustardSeedNetworks/seed/commit/50de8bb744b3a9dfc06f67399268ff1e5eb0b84a))

## [0.214.17](https://github.com/MustardSeedNetworks/seed/compare/v0.214.16...v0.214.17) (2026-09-07)


### Bug Fixes

* **ui:** give a viewer the settings drawer read-only, not a notice ([#2487](https://github.com/MustardSeedNetworks/seed/issues/2487)) ([57271b4](https://github.com/MustardSeedNetworks/seed/commit/57271b4d1c3bd988aec0079412cafca787df64bc))

## [0.214.16](https://github.com/MustardSeedNetworks/seed/compare/v0.214.15...v0.214.16) (2026-09-07)


### Miscellaneous

* **deps:** lock file maintenance ([#2485](https://github.com/MustardSeedNetworks/seed/issues/2485)) ([67d3520](https://github.com/MustardSeedNetworks/seed/commit/67d3520a97cb0b087e58152272944685e6ef3bcd))

## [0.214.15](https://github.com/MustardSeedNetworks/seed/compare/v0.214.14...v0.214.15) (2026-09-07)


### Code Refactoring

* **ui:** split the last two settings files off the size baseline ([#2483](https://github.com/MustardSeedNetworks/seed/issues/2483)) ([8eb6faf](https://github.com/MustardSeedNetworks/seed/commit/8eb6faf9cabcd3d00405c634be13fe11d7f7be27)), closes [#2467](https://github.com/MustardSeedNetworks/seed/issues/2467)

## [0.214.14](https://github.com/MustardSeedNetworks/seed/compare/v0.214.13...v0.214.14) (2026-09-07)


### Miscellaneous

* **deps:** lock file maintenance ([#2480](https://github.com/MustardSeedNetworks/seed/issues/2480)) ([915e180](https://github.com/MustardSeedNetworks/seed/commit/915e180557fff6aff744c8457a3a1b77289d920d))
* **deps:** lock file maintenance ([#2482](https://github.com/MustardSeedNetworks/seed/issues/2482)) ([9db294a](https://github.com/MustardSeedNetworks/seed/commit/9db294a7f6dd12b5ae67053642c930dd8e0c8098))

## [0.214.13](https://github.com/MustardSeedNetworks/seed/compare/v0.214.12...v0.214.13) (2026-09-07)


### Miscellaneous

* **deps:** lock file maintenance ([#2477](https://github.com/MustardSeedNetworks/seed/issues/2477)) ([bcd703b](https://github.com/MustardSeedNetworks/seed/commit/bcd703b30ca53f3d8dfa8b543740605806c2d728))

## [0.214.12](https://github.com/MustardSeedNetworks/seed/compare/v0.214.11...v0.214.12) (2026-09-07)


### Bug Fixes

* **ui:** gate the three settings sections that had to shrink first ([#2467](https://github.com/MustardSeedNetworks/seed/issues/2467)) ([#2473](https://github.com/MustardSeedNetworks/seed/issues/2473)) ([8af434b](https://github.com/MustardSeedNetworks/seed/commit/8af434b36f6b3783ab0c8b81dc324831f8f9930a))

## [0.214.11](https://github.com/MustardSeedNetworks/seed/compare/v0.214.10...v0.214.11) (2026-09-07)


### Bug Fixes

* **snmp:** reload the poller when polling targets change through the API ([#2461](https://github.com/MustardSeedNetworks/seed/issues/2461)) ([2e7c33d](https://github.com/MustardSeedNetworks/seed/commit/2e7c33d2a011dd281f666f7fa4fd7d7190b860ed))

## [0.214.10](https://github.com/MustardSeedNetworks/seed/compare/v0.214.9...v0.214.10) (2026-09-07)


### Bug Fixes

* **ui:** gate the settings sections that also carry a read ([#2467](https://github.com/MustardSeedNetworks/seed/issues/2467)) ([#2470](https://github.com/MustardSeedNetworks/seed/issues/2470)) ([cbf7b79](https://github.com/MustardSeedNetworks/seed/commit/cbf7b79a54f5a2aaae715fae9104e001fcf54c77))

## [0.214.9](https://github.com/MustardSeedNetworks/seed/compare/v0.214.8...v0.214.9) (2026-09-07)


### Bug Fixes

* **ui:** let a viewer read the settings sections without mutating them ([#2468](https://github.com/MustardSeedNetworks/seed/issues/2468)) ([6de3c78](https://github.com/MustardSeedNetworks/seed/commit/6de3c784e93ed43009bc0f2f5eeb7ec5f12cba74)), closes [#2467](https://github.com/MustardSeedNetworks/seed/issues/2467)

## [0.214.8](https://github.com/MustardSeedNetworks/seed/compare/v0.214.7...v0.214.8) (2026-09-07)


### Bug Fixes

* **ui:** hide the write controls a viewer's role cannot use ([#2465](https://github.com/MustardSeedNetworks/seed/issues/2465)) ([1c520c5](https://github.com/MustardSeedNetworks/seed/commit/1c520c53b0456e181e2abb960f07b6a735093897)), closes [#2464](https://github.com/MustardSeedNetworks/seed/issues/2464)

## [0.214.7](https://github.com/MustardSeedNetworks/seed/compare/v0.214.6...v0.214.7) (2026-09-06)


### Documentation

* **audits:** seed against the niac hospital pack, first S4-4 run ([#2457](https://github.com/MustardSeedNetworks/seed/issues/2457)) ([49f701c](https://github.com/MustardSeedNetworks/seed/commit/49f701cbae6ddacec0fbee0f4182321fc0ddcaf1))


### Miscellaneous

* **deps:** lock file maintenance ([#2451](https://github.com/MustardSeedNetworks/seed/issues/2451)) ([5e9f875](https://github.com/MustardSeedNetworks/seed/commit/5e9f87552a1dc23ca425ab71af452213b5bc2644))

## [0.214.6](https://github.com/MustardSeedNetworks/seed/compare/v0.214.5...v0.214.6) (2026-09-06)


### Miscellaneous

* **deps:** update dependency @biomejs/biome to v2.5.12 ([#2447](https://github.com/MustardSeedNetworks/seed/issues/2447)) ([ed64c32](https://github.com/MustardSeedNetworks/seed/commit/ed64c32aeff5af7249a36473742d0ee365b8d5a8))

## [0.214.5](https://github.com/MustardSeedNetworks/seed/compare/v0.214.4...v0.214.5) (2026-09-06)


### Bug Fixes

* **deps:** update dependency react-hook-form to v7.87.0 ([#2443](https://github.com/MustardSeedNetworks/seed/issues/2443)) ([52e42a0](https://github.com/MustardSeedNetworks/seed/commit/52e42a054cc1b8ec9e88354726d33bdf0f3b93af))


### Continuous Integration

* install the pinned golangci-lint when the local version differs ([#2445](https://github.com/MustardSeedNetworks/seed/issues/2445)) ([60ecde6](https://github.com/MustardSeedNetworks/seed/commit/60ecde66ac1d0b2c5f13324f58390f503d7d8cce))

## [0.214.4](https://github.com/MustardSeedNetworks/seed/compare/v0.214.3...v0.214.4) (2026-09-06)


### Bug Fixes

* **system:** stop TestCollectorCloseStopsTheSampler failing on healthy code ([#2438](https://github.com/MustardSeedNetworks/seed/issues/2438)) ([60de470](https://github.com/MustardSeedNetworks/seed/commit/60de470bd82febbb6833a65ac48fe12d0d5e52bf)), closes [#2361](https://github.com/MustardSeedNetworks/seed/issues/2361)
* **ui:** stop calling two paths that no route serves ([#2388](https://github.com/MustardSeedNetworks/seed/issues/2388)) ([e8cf318](https://github.com/MustardSeedNetworks/seed/commit/e8cf318e409e337c5fb62cbbc8a702952711f82a))


### Continuous Integration

* retry a failed main run once so a flake cannot hold a release ([#2431](https://github.com/MustardSeedNetworks/seed/issues/2431)) ([8a18d09](https://github.com/MustardSeedNetworks/seed/commit/8a18d099edc7e8746428812a06754ea0cd3b9df8))


### Miscellaneous

* **deps:** update pre-commit hook gitleaks/gitleaks to v8.30.1 ([#2439](https://github.com/MustardSeedNetworks/seed/issues/2439)) ([1617ec8](https://github.com/MustardSeedNetworks/seed/commit/1617ec84dda517bb31ff1f3310e97daa94a315a8))
* **deps:** update pre-commit hook koalaman/shellcheck-precommit to v0.11.0 ([#2441](https://github.com/MustardSeedNetworks/seed/issues/2441)) ([c2d05bc](https://github.com/MustardSeedNetworks/seed/commit/c2d05bc19d40bffa07f649491265b3e995a2db44))

## [0.214.3](https://github.com/MustardSeedNetworks/seed/compare/v0.214.2...v0.214.3) (2026-09-05)


### Miscellaneous

* **deps:** lock file maintenance ([#2436](https://github.com/MustardSeedNetworks/seed/issues/2436)) ([f8fbd85](https://github.com/MustardSeedNetworks/seed/commit/f8fbd850883e19f4b8c96fb7b0245ed26f1b5b3f))

## [0.214.2](https://github.com/MustardSeedNetworks/seed/compare/v0.214.1...v0.214.2) (2026-09-05)


### Miscellaneous

* **deps:** lock file maintenance ([#2434](https://github.com/MustardSeedNetworks/seed/issues/2434)) ([c99b9f0](https://github.com/MustardSeedNetworks/seed/commit/c99b9f0c72740247a62357a5131c06ce7ed719ab))
* **deps:** update dependency fast-uri to v4.1.4 ([#2433](https://github.com/MustardSeedNetworks/seed/issues/2433)) ([68c9d74](https://github.com/MustardSeedNetworks/seed/commit/68c9d741cd7861ef6c9915d73d187e5ae8af45bd))

## [0.214.1](https://github.com/MustardSeedNetworks/seed/compare/v0.214.0...v0.214.1) (2026-09-05)


### Code Refactoring

* **windows:** clear every GOOS=windows lint finding and answer VLAN ops honestly where unsupported ([#2421](https://github.com/MustardSeedNetworks/seed/issues/2421)) ([3d7b9cb](https://github.com/MustardSeedNetworks/seed/commit/3d7b9cb6fc7763ac82fe6bf197ef15c3821630c3))


### Continuous Integration

* give release-please's gh calls a repository ([#2429](https://github.com/MustardSeedNetworks/seed/issues/2429)) ([7b815e5](https://github.com/MustardSeedNetworks/seed/commit/7b815e5910d2033c6c93659bab687775c22a0319)), closes [#2428](https://github.com/MustardSeedNetworks/seed/issues/2428)

## [0.214.0](https://github.com/MustardSeedNetworks/seed/compare/v0.213.51...v0.214.0) (2026-09-05)


### ⚠ BREAKING CHANGES

* remove Wi-Fi survey UI, docs, and CLI help ([#1936](https://github.com/MustardSeedNetworks/seed/issues/1936))
* **wifi:** remove survey API runtime and survey_samples table ([#1934](https://github.com/MustardSeedNetworks/seed/issues/1934))

### Features

* **anomaly:** daily-rollup census of the anomaly store (ADR-0028) ([#1650](https://github.com/MustardSeedNetworks/seed/issues/1650)) ([97aab3e](https://github.com/MustardSeedNetworks/seed/commit/97aab3ec2598a3ceb9d8976746dcf7483b058041))
* **anomaly:** re-derive catalog-static impact/followUps on store read (ADR-0029) ([#1653](https://github.com/MustardSeedNetworks/seed/issues/1653)) ([be81b0d](https://github.com/MustardSeedNetworks/seed/commit/be81b0db76e31a7fccc749b0cc9b58a0f5bf3e56))
* **api:** device-credential vault CRUD endpoints ([#2116](https://github.com/MustardSeedNetworks/seed/issues/2116)) ([3d30ced](https://github.com/MustardSeedNetworks/seed/commit/3d30ced388c8312661dbcbca2f0c0f26328c4db7))
* **api:** gate the port scanner, and add the insecure-ports preset ([#2134](https://github.com/MustardSeedNetworks/seed/issues/2134)) ([9eb7d4b](https://github.com/MustardSeedNetworks/seed/commit/9eb7d4b42bc4c9b15d081e6945b64c183a0eba95))
* **auth:** carry the session's owning client as an unforgeable claim ([#1992](https://github.com/MustardSeedNetworks/seed/issues/1992)) ([f14cf1c](https://github.com/MustardSeedNetworks/seed/commit/f14cf1c24808b4ce793ae42f6846928de3d1c80a)), closes [#1797](https://github.com/MustardSeedNetworks/seed/issues/1797)
* **build:** enable the React Compiler, keeping every existing memo ([#1993](https://github.com/MustardSeedNetworks/seed/issues/1993)) ([87cf357](https://github.com/MustardSeedNetworks/seed/commit/87cf3570622fbdc2bf32389e753837c20c91cdb7))
* **capabilities:** make the platform support matrix a build artifact ([#2310](https://github.com/MustardSeedNetworks/seed/issues/2310)) ([6e31aad](https://github.com/MustardSeedNetworks/seed/commit/6e31aad15365be6a51797a2835c02bf44ced8826))
* **ci:** run the fifty benchmarks, and gate on allocations rather than time ([#2125](https://github.com/MustardSeedNetworks/seed/issues/2125)) ([f8fb441](https://github.com/MustardSeedNetworks/seed/commit/f8fb441d4aa3ffbe3538ff9b2a57c0cfcda6e8fc))
* **credentials:** device-credential CRUD use-case with write-only secrets ([#2114](https://github.com/MustardSeedNetworks/seed/issues/2114)) ([c873968](https://github.com/MustardSeedNetworks/seed/commit/c8739687eeab6ed9224883c6463ea85321389023))
* **database:** list a client's device credentials ([#2113](https://github.com/MustardSeedNetworks/seed/issues/2113)) ([ee7a33f](https://github.com/MustardSeedNetworks/seed/commit/ee7a33f602ab3eb63dc669a36de058e5afc6aa96))
* **dhcp:** expose forced lease renewal ([#2276](https://github.com/MustardSeedNetworks/seed/issues/2276)) ([e1ae3ac](https://github.com/MustardSeedNetworks/seed/commit/e1ae3ace2b6f7258f41c63db1bfda57249c8bfc4))
* **dhcp:** expose the DHCP lease, and stop grading it on a stopwatch ([#2137](https://github.com/MustardSeedNetworks/seed/issues/2137)) ([4cead74](https://github.com/MustardSeedNetworks/seed/commit/4cead743e655ebc4e22c119e23bdc9ec94a7fa26))
* **discovery:** accumulate repeated traces, and match replies to probes ([#2319](https://github.com/MustardSeedNetworks/seed/issues/2319)) ([69a4402](https://github.com/MustardSeedNetworks/seed/commit/69a4402af5969fa8909647cfdd5a2b59ff636fcd))
* **discovery:** discover the path MTU, and say when the answer is a guess ([#2321](https://github.com/MustardSeedNetworks/seed/issues/2321)) ([d6840d6](https://github.com/MustardSeedNetworks/seed/commit/d6840d6ad007879f19747ed43d8ebf944a453ae3))
* **discovery:** enumerate the routes a load balancer is actually using ([#2323](https://github.com/MustardSeedNetworks/seed/issues/2323)) ([26f4b24](https://github.com/MustardSeedNetworks/seed/commit/26f4b2466890652daa3cc4ef3d8eb365d70a060a))
* **discovery:** record the VLAN each neighbour was heard on ([#1935](https://github.com/MustardSeedNetworks/seed/issues/1935)) ([c0042dd](https://github.com/MustardSeedNetworks/seed/commit/c0042dde587d4c3fdd3b5fb526612f541659c924)), closes [#1929](https://github.com/MustardSeedNetworks/seed/issues/1929)
* **macos:** add a reliable Location Services status check ([#2077](https://github.com/MustardSeedNetworks/seed/issues/2077)) ([e7badcd](https://github.com/MustardSeedNetworks/seed/commit/e7badcd80eeaa8e26682371870a216b9e67970fe))
* **macos:** sign the daemon and add installer notarization ([#2084](https://github.com/MustardSeedNetworks/seed/issues/2084)) ([932c86e](https://github.com/MustardSeedNetworks/seed/commit/932c86ed0fe59b8a6c79cdee43fe3be60c456d35))
* **netif:** reject static IP configurations that cannot work ([#2300](https://github.com/MustardSeedNetworks/seed/issues/2300)) ([6cf36d2](https://github.com/MustardSeedNetworks/seed/commit/6cf36d26610197090122a01cc1a99630919c15c4)), closes [#50](https://github.com/MustardSeedNetworks/seed/issues/50)
* **network:** expose this device's own neighbour cache ([#2313](https://github.com/MustardSeedNetworks/seed/issues/2313)) ([b2bda1e](https://github.com/MustardSeedNetworks/seed/commit/b2bda1e07ad05913d76acc0a84b65f1e896ab892))
* **path:** run continuous path monitoring as a cancellable job ([#2320](https://github.com/MustardSeedNetworks/seed/issues/2320)) ([baffb8c](https://github.com/MustardSeedNetworks/seed/commit/baffb8c529b71afaa1bef84acf84904e3c1f10bf))
* **polling:** resolve SNMP credentials and fail closed without them ([#1933](https://github.com/MustardSeedNetworks/seed/issues/1933)) ([26b0b09](https://github.com/MustardSeedNetworks/seed/commit/26b0b09c604de758c8becf7e75f52e42f90cb3c1))
* **reports:** expose the reporting service over the API ([#2156](https://github.com/MustardSeedNetworks/seed/issues/2156)) ([7ddba61](https://github.com/MustardSeedNetworks/seed/commit/7ddba617c0c72d2e29bff3fbaa48a9b0351ea8a8))
* **reports:** make the Reports page actually list and manage reports ([#2157](https://github.com/MustardSeedNetworks/seed/issues/2157)) ([3ff4f9d](https://github.com/MustardSeedNetworks/seed/commit/3ff4f9dbbab342270849666aa85631604998cbce)), closes [#2154](https://github.com/MustardSeedNetworks/seed/issues/2154)
* **security:** add the guest-network audit target editor ([#2301](https://github.com/MustardSeedNetworks/seed/issues/2301)) ([c3132c1](https://github.com/MustardSeedNetworks/seed/commit/c3132c13a5685a0831391cfffdb7cd847def55ca))
* **security:** add the insecure port scan card ([#2309](https://github.com/MustardSeedNetworks/seed/issues/2309)) ([fb140b3](https://github.com/MustardSeedNetworks/seed/commit/fb140b39e173d32e8417a9a074848715adba4422)), closes [#347](https://github.com/MustardSeedNetworks/seed/issues/347)
* **snmp:** discover IPv6 neighbours, and pick an address worth storing ([#2329](https://github.com/MustardSeedNetworks/seed/issues/2329)) ([acfb02a](https://github.com/MustardSeedNetworks/seed/commit/acfb02a65a6e79714a628e5fd7365133befad649)), closes [#1371](https://github.com/MustardSeedNetworks/seed/issues/1371)
* **ui:** add RequireRole/RequireAdmin gate + hide user mgmt from non-admins ([#1254](https://github.com/MustardSeedNetworks/seed/issues/1254)) ([#1586](https://github.com/MustardSeedNetworks/seed/issues/1586)) ([0ee5694](https://github.com/MustardSeedNetworks/seed/commit/0ee569495c9e1ea2efbd41a5c6b7ff3207d24cde))
* **ui:** adopt the Card grid archetype and make card absence explain itself ([#1976](https://github.com/MustardSeedNetworks/seed/issues/1976)) ([95891d2](https://github.com/MustardSeedNetworks/seed/commit/95891d2ca9834133aced87c613ea1c7a705aab86))
* **ui:** hold the UI to the 480px minimum it publishes ([#2317](https://github.com/MustardSeedNetworks/seed/issues/2317)) ([ef2793f](https://github.com/MustardSeedNetworks/seed/commit/ef2793f80a25392964592b89c913255bced25d62))
* **ui:** per-item module accent colour in the sidebar (M1 follow-up) ([#1682](https://github.com/MustardSeedNetworks/seed/issues/1682)) ([2aa1f1c](https://github.com/MustardSeedNetworks/seed/commit/2aa1f1c730fd9da38315f6417dff246eee0d9558))
* **ui:** point the header's help at the drawer and add the List + detail archetype ([#1948](https://github.com/MustardSeedNetworks/seed/issues/1948)) ([650c779](https://github.com/MustardSeedNetworks/seed/commit/650c77908dcded91b5e536493a0c71d6fbe28554))
* **ui:** tell the operator when a platform cannot do something ([#2315](https://github.com/MustardSeedNetworks/seed/issues/2315)) ([3167902](https://github.com/MustardSeedNetworks/seed/commit/316790225032f7978d9ff7fbfecc5b686df53298))
* **wifi:** add macOS Wi-Fi helper agent so the daemon can scan ([#2058](https://github.com/MustardSeedNetworks/seed/issues/2058)) ([938594e](https://github.com/MustardSeedNetworks/seed/commit/938594efe31dddd40b76493b47544d3dc75dca50))
* **wifi:** replace darwin airport and networksetup with CoreWLAN ([#2056](https://github.com/MustardSeedNetworks/seed/issues/2056)) ([e0a4a05](https://github.com/MustardSeedNetworks/seed/commit/e0a4a05c761630a5f4303640c415d47ac702e2b1))


### Bug Fixes

* **a11y:** clear the last ten violations and gate the build on axe ([#2282](https://github.com/MustardSeedNetworks/seed/issues/2282)) ([652b9c4](https://github.com/MustardSeedNetworks/seed/commit/652b9c4374c13501c1469767545d13bb26b0170b))
* **a11y:** name the modals and the channel-graph paths ([#2280](https://github.com/MustardSeedNetworks/seed/issues/2280)) ([1715881](https://github.com/MustardSeedNetworks/seed/commit/1715881f0e58e19bc7ce3554f89b08acaa38e766)), closes [#2099](https://github.com/MustardSeedNetworks/seed/issues/2099)
* **api:** detect an in-use port by the Winsock errno on Windows ([#2111](https://github.com/MustardSeedNetworks/seed/issues/2111)) ([37f594a](https://github.com/MustardSeedNetworks/seed/commit/37f594a147a3f0055507b47def65705d6861f031)), closes [#2096](https://github.com/MustardSeedNetworks/seed/issues/2096)
* **api:** keep licence activation state out of the real config directory ([#2267](https://github.com/MustardSeedNetworks/seed/issues/2267)) ([2f80dc8](https://github.com/MustardSeedNetworks/seed/commit/2f80dc8cccaf4407aa724f4169615a2d96439afa)), closes [#2155](https://github.com/MustardSeedNetworks/seed/issues/2155)
* **api:** route the profiles API to its handler ([#2331](https://github.com/MustardSeedNetworks/seed/issues/2331)) ([50d2546](https://github.com/MustardSeedNetworks/seed/commit/50d2546e78e94cb33b06541d324df78561c96433)), closes [#2330](https://github.com/MustardSeedNetworks/seed/issues/2330)
* **api:** the iperf server route answered 405 to every method it declared ([#2397](https://github.com/MustardSeedNetworks/seed/issues/2397)) ([748a71b](https://github.com/MustardSeedNetworks/seed/commit/748a71b3810e0de0d0c11bd7531dbdb4c3e63db5)), closes [#1254](https://github.com/MustardSeedNetworks/seed/issues/1254)
* **auth:** do not let a stale 401 expire the session that replaced it ([#2208](https://github.com/MustardSeedNetworks/seed/issues/2208)) ([9a2ef06](https://github.com/MustardSeedNetworks/seed/commit/9a2ef067fe0f0572534a5efd8541b7fa29a29833)), closes [#2204](https://github.com/MustardSeedNetworks/seed/issues/2204)
* **auth:** emit reason=role on auth.forbidden so the fleet SIEM split works ([#2386](https://github.com/MustardSeedNetworks/seed/issues/2386)) ([055300b](https://github.com/MustardSeedNetworks/seed/commit/055300b4e316e8d1bd1c506024ab1156305e139c)), closes [#2385](https://github.com/MustardSeedNetworks/seed/issues/2385)
* **auth:** give every minted token a unique id ([#2215](https://github.com/MustardSeedNetworks/seed/issues/2215)) ([7b03248](https://github.com/MustardSeedNetworks/seed/commit/7b0324861b86543120d479cb082df8213d2b26b3)), closes [#2214](https://github.com/MustardSeedNetworks/seed/issues/2214)
* **auth:** give the login request a deadline ([#2248](https://github.com/MustardSeedNetworks/seed/issues/2248)) ([70ea683](https://github.com/MustardSeedNetworks/seed/commit/70ea68356da481d66a81ff9042289c091dd68fa3))
* **auth:** stop the mount probe clearing a login's loading state ([#2266](https://github.com/MustardSeedNetworks/seed/issues/2266)) ([fcded18](https://github.com/MustardSeedNetworks/seed/commit/fcded1868d3dcb68d514af10dbf2200936766522)), closes [#2256](https://github.com/MustardSeedNetworks/seed/issues/2256)
* **auth:** stop unauthenticated page loads from spending the login budget ([#2185](https://github.com/MustardSeedNetworks/seed/issues/2185)) ([4bd4250](https://github.com/MustardSeedNetworks/seed/commit/4bd425028ad805948d0076c5961cb93d76db5117)), closes [#2178](https://github.com/MustardSeedNetworks/seed/issues/2178)
* **build:** honest quality gates — propagate exit codes, fix hidden lint/race findings ([#1723](https://github.com/MustardSeedNetworks/seed/issues/1723)) ([474fcaf](https://github.com/MustardSeedNetworks/seed/commit/474fcafc4a5d974981dd6392035db2f89e67dc65))
* **ci:** bound apt steps so a stalled mirror fails fast ([#1878](https://github.com/MustardSeedNetworks/seed/issues/1878)) ([1419165](https://github.com/MustardSeedNetworks/seed/commit/1419165ab00f0c7a80333282f0a60f9f1799d43e))
* **ci:** bound apt waits in Playwright OS-deps step ([#1876](https://github.com/MustardSeedNetworks/seed/issues/1876)) ([33546e5](https://github.com/MustardSeedNetworks/seed/commit/33546e580c1f4b42fee80a3e72513be50adf3941))
* **ci:** exempt bot PRs from the required PR-body check ([#1847](https://github.com/MustardSeedNetworks/seed/issues/1847)) ([f6e2b1e](https://github.com/MustardSeedNetworks/seed/commit/f6e2b1e570271662f7b89f8c28aaefaf8fc7a6cf))
* **ci:** give markdown lint a base ref in the merge queue ([#1901](https://github.com/MustardSeedNetworks/seed/issues/1901)) ([3c2d3e8](https://github.com/MustardSeedNetworks/seed/commit/3c2d3e8c2717b6345dceaa10aef7df1bd68f1b40))
* **ci:** make the issue-title gate clear itself and accept the house style ([#2269](https://github.com/MustardSeedNetworks/seed/issues/2269)) ([cce3f09](https://github.com/MustardSeedNetworks/seed/commit/cce3f09b83f1a4b2df9100697b45742dc5df84d4))
* **ci:** ratchet the vitest coverage thresholds, and actually run them ([#2102](https://github.com/MustardSeedNetworks/seed/issues/2102)) ([40224aa](https://github.com/MustardSeedNetworks/seed/commit/40224aa5c9671bd4d869289851821ff055a902f8)), closes [#485](https://github.com/MustardSeedNetworks/seed/issues/485)
* **ci:** replace the hand-rolled apt wrappers with the fleet composite ([#1958](https://github.com/MustardSeedNetworks/seed/issues/1958)) ([12568ec](https://github.com/MustardSeedNetworks/seed/commit/12568ec742d1d77e29460aa805f3ed654c565637))
* **ci:** request the workflows scope for the release-please token ([#2107](https://github.com/MustardSeedNetworks/seed/issues/2107)) ([ed5a98d](https://github.com/MustardSeedNetworks/seed/commit/ed5a98d6f96d4597870687190938d9eb625d791d))
* **ci:** restore the reachability baseline, which merged empty ([#2144](https://github.com/MustardSeedNetworks/seed/issues/2144)) ([45f159e](https://github.com/MustardSeedNetworks/seed/commit/45f159e1e88f69ff68c5c5d6edbeba5991aa8e07))
* **ci:** run the E2E jobs in Playwright's container image ([#1961](https://github.com/MustardSeedNetworks/seed/issues/1961)) ([bf22ddb](https://github.com/MustardSeedNetworks/seed/commit/bf22ddb8df79b587699547276ea42581aa4d0137))
* **ci:** stop the TODO tracker reporting placeholders and piling up issues ([#2092](https://github.com/MustardSeedNetworks/seed/issues/2092)) ([5bbda36](https://github.com/MustardSeedNetworks/seed/commit/5bbda366e3fb6fd052610f456237b968533f2eeb)), closes [#2091](https://github.com/MustardSeedNetworks/seed/issues/2091)
* **ci:** wait out dpkg lock contention instead of retrying into it ([#1956](https://github.com/MustardSeedNetworks/seed/issues/1956)) ([4c7c429](https://github.com/MustardSeedNetworks/seed/commit/4c7c42956981ed38a6523fa6383194f1a83b33cc))
* **cmd:** create the database directory and never build reporting without one ([#2382](https://github.com/MustardSeedNetworks/seed/issues/2382)) ([7885284](https://github.com/MustardSeedNetworks/seed/commit/78852842c432a827c547813410f4ac2b98dc0a38)), closes [#2380](https://github.com/MustardSeedNetworks/seed/issues/2380)
* **config:** migrate renamed keys instead of refusing to start ([#2303](https://github.com/MustardSeedNetworks/seed/issues/2303)) ([1870f82](https://github.com/MustardSeedNetworks/seed/commit/1870f8216f608835b55347d5abea0f9aae3691a5)), closes [#2302](https://github.com/MustardSeedNetworks/seed/issues/2302)
* **config:** size interface lists without an overflowable expression ([#2306](https://github.com/MustardSeedNetworks/seed/issues/2306)) ([a4e05f9](https://github.com/MustardSeedNetworks/seed/commit/a4e05f973eb6bd6d8f426844b515498629db7955))
* **config:** strip removed keys instead of crash-looping the daemon on upgrade ([#2381](https://github.com/MustardSeedNetworks/seed/issues/2381)) ([fa435d5](https://github.com/MustardSeedNetworks/seed/commit/fa435d521b48c991bbbcbd926ffaa652f55695a2))
* **config:** tighten the gateway ping and DNS default thresholds ([#2097](https://github.com/MustardSeedNetworks/seed/issues/2097)) ([b83b5a0](https://github.com/MustardSeedNetworks/seed/commit/b83b5a0a47587a4deccfbbf9d7d18cbcae74a114)), closes [#341](https://github.com/MustardSeedNetworks/seed/issues/341)
* **csrf:** gate CSRF session key on JWT structure ([#1757](https://github.com/MustardSeedNetworks/seed/issues/1757)) ([e1dbefe](https://github.com/MustardSeedNetworks/seed/commit/e1dbefe7a6c1114bdb2dc76e7d02a962a7f50a01))
* **database:** de-collide anomaly census test fixtures (flaky) ([#1670](https://github.com/MustardSeedNetworks/seed/issues/1670)) ([c6414cd](https://github.com/MustardSeedNetworks/seed/commit/c6414cd709511719595dce59560ccca8cffddd7b))
* **database:** enforce foreign keys across pool ([#1787](https://github.com/MustardSeedNetworks/seed/issues/1787)) ([a90f5cf](https://github.com/MustardSeedNetworks/seed/commit/a90f5cf266e52e11543379e3b811ed22f771c8ce))
* **deps:** bump golang.org/x/mod to v0.40.0 for CVE-2026-56864/56865 ([#1983](https://github.com/MustardSeedNetworks/seed/issues/1983)) ([5eb06cb](https://github.com/MustardSeedNetworks/seed/commit/5eb06cbf41787f4fec9abff0e1f9af76b8f7fc83)), closes [#1982](https://github.com/MustardSeedNetworks/seed/issues/1982)
* **deps:** let npm regenerate the lockfile, which unblocks Renovate ([#2011](https://github.com/MustardSeedNetworks/seed/issues/2011)) ([8665e36](https://github.com/MustardSeedNetworks/seed/commit/8665e36bbd7db3853ef6e385a105c9c7d871354c))
* **deps:** update dependency @hookform/resolvers to v5.9.1 ([#1987](https://github.com/MustardSeedNetworks/seed/issues/1987)) ([f00df75](https://github.com/MustardSeedNetworks/seed/commit/f00df75e328e1a7720880cf0a4ceaa26fd84e340))
* **deps:** update dependency @tanstack/react-query to v5.102.0 ([#2105](https://github.com/MustardSeedNetworks/seed/issues/2105)) ([aa0d14a](https://github.com/MustardSeedNetworks/seed/commit/aa0d14a20646c203c83e9f23e12873b79d5d2551))
* **deps:** update dependency @tanstack/react-query to v5.102.1 ([#2120](https://github.com/MustardSeedNetworks/seed/issues/2120)) ([a260166](https://github.com/MustardSeedNetworks/seed/commit/a26016649920e8440697245d43be23cc0ff5001c))
* **deps:** update dependency @tanstack/react-query to v5.102.2 ([#2129](https://github.com/MustardSeedNetworks/seed/issues/2129)) ([65293fb](https://github.com/MustardSeedNetworks/seed/commit/65293fb55348d79d018f7eb174edcec832ffe031))
* **deps:** update dependency @tanstack/react-query to v5.102.3 ([#2171](https://github.com/MustardSeedNetworks/seed/issues/2171)) ([e429fa4](https://github.com/MustardSeedNetworks/seed/commit/e429fa4b9c065b1b556386d2430c7840017cfada))
* **deps:** update dependency @tanstack/react-query to v5.102.4 ([#2200](https://github.com/MustardSeedNetworks/seed/issues/2200)) ([8c38054](https://github.com/MustardSeedNetworks/seed/commit/8c3805412cd6af848dddedfebd2f003c0fa2766e))
* **deps:** update dependency @tanstack/react-query to v5.102.5 ([#2216](https://github.com/MustardSeedNetworks/seed/issues/2216)) ([c9adcef](https://github.com/MustardSeedNetworks/seed/commit/c9adcef5515da2d323b0cc897953c37c957aa4e2))
* **deps:** update dependency @tanstack/react-query to v5.102.6 ([#2225](https://github.com/MustardSeedNetworks/seed/issues/2225)) ([69e3097](https://github.com/MustardSeedNetworks/seed/commit/69e30979334f1c5438f366e0f01a1b2676e2b89c))
* **deps:** update dependency @tanstack/react-query to v5.102.7 ([#2232](https://github.com/MustardSeedNetworks/seed/issues/2232)) ([c156565](https://github.com/MustardSeedNetworks/seed/commit/c15656501cb8841e2d7cfb4244cf3d817c6f69bb))
* **deps:** update dependency @tanstack/react-query to v5.102.8 ([#2240](https://github.com/MustardSeedNetworks/seed/issues/2240)) ([c52555c](https://github.com/MustardSeedNetworks/seed/commit/c52555cf942ede56179a1203db23e2f6056774bf))
* **deps:** update dependency @tanstack/react-query to v5.102.8 ([#2345](https://github.com/MustardSeedNetworks/seed/issues/2345)) ([45b0019](https://github.com/MustardSeedNetworks/seed/commit/45b001939fa1108a7cfb1742238d21ad8d61ac90))
* **deps:** update dependency i18next to v26.4.0 ([#1841](https://github.com/MustardSeedNetworks/seed/issues/1841)) ([318f27e](https://github.com/MustardSeedNetworks/seed/commit/318f27e3600008b3e4c7095bee43a04cd22ea93f))
* **deps:** update dependency i18next to v26.4.0 ([#2036](https://github.com/MustardSeedNetworks/seed/issues/2036)) ([df6fde6](https://github.com/MustardSeedNetworks/seed/commit/df6fde6d770d3b146a40716bdc973a3ad20ee06b))
* **deps:** update dependency immer to v11.1.16 ([#1842](https://github.com/MustardSeedNetworks/seed/issues/1842)) ([1121303](https://github.com/MustardSeedNetworks/seed/commit/1121303fe07852eb472871bb24043d0d3bcd1bf6))
* **deps:** update dependency immer to v11.1.17 ([#1965](https://github.com/MustardSeedNetworks/seed/issues/1965)) ([4588564](https://github.com/MustardSeedNetworks/seed/commit/4588564ab4647e06b1d0dc811b7b6ad9a286f935))
* **deps:** update dependency immer to v11.1.18 ([#2016](https://github.com/MustardSeedNetworks/seed/issues/2016)) ([33b6637](https://github.com/MustardSeedNetworks/seed/commit/33b66370d9c7cc883749d8d848050de585d6200f))
* **deps:** update dependency immer to v11.1.18 ([#2024](https://github.com/MustardSeedNetworks/seed/issues/2024)) ([3053d6a](https://github.com/MustardSeedNetworks/seed/commit/3053d6a1ccdac8f2c6939cfbe3ca7f0fcdfddb8b))
* **deps:** update dependency lucide-react to v1.32.0 ([#2000](https://github.com/MustardSeedNetworks/seed/issues/2000)) ([ee90789](https://github.com/MustardSeedNetworks/seed/commit/ee9078948d932f64f6838c67d0af3b91a0b46519))
* **deps:** update dependency lucide-react to v1.33.0 ([#2017](https://github.com/MustardSeedNetworks/seed/issues/2017)) ([b638a03](https://github.com/MustardSeedNetworks/seed/commit/b638a03ed619ce8a5ef19b544e15c64f501878f0))
* **deps:** update dependency lucide-react to v1.33.0 ([#2027](https://github.com/MustardSeedNetworks/seed/issues/2027)) ([bec6850](https://github.com/MustardSeedNetworks/seed/commit/bec6850b6004dbff83dced04b465ab03c79f29f8))
* **deps:** update dependency lucide-react to v1.34.0 ([#2146](https://github.com/MustardSeedNetworks/seed/issues/2146)) ([79cf10a](https://github.com/MustardSeedNetworks/seed/commit/79cf10af4c248a59e18985d3b7a1a72296b8c030))
* **deps:** update dependency react-hook-form to v7.86.0 ([#2018](https://github.com/MustardSeedNetworks/seed/issues/2018)) ([49794a6](https://github.com/MustardSeedNetworks/seed/commit/49794a6ab11445d2d300095b74492d447ee54c27))
* **deps:** update dependency react-i18next to v17.0.12 ([#1843](https://github.com/MustardSeedNetworks/seed/issues/1843)) ([e9cbb33](https://github.com/MustardSeedNetworks/seed/commit/e9cbb33d6507589ccdf72a6d7f24ba4d51648027))
* **deps:** update dependency react-i18next to v17.0.12 ([#2038](https://github.com/MustardSeedNetworks/seed/issues/2038)) ([8431d7b](https://github.com/MustardSeedNetworks/seed/commit/8431d7b7bb7d8ec4dcc251d59472d8229703f608))
* **deps:** update go dependencies ([#1845](https://github.com/MustardSeedNetworks/seed/issues/1845)) ([926e9ae](https://github.com/MustardSeedNetworks/seed/commit/926e9aee194bd20f08fcf7a2b23780f2ca5aac52))
* **deps:** update module github.com/go-webauthn/webauthn to v0.18.0 ([#2152](https://github.com/MustardSeedNetworks/seed/issues/2152)) ([a64bb45](https://github.com/MustardSeedNetworks/seed/commit/a64bb458434fa647976aff4eb35b97423a321fcd))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.5.0 ([#2057](https://github.com/MustardSeedNetworks/seed/issues/2057)) ([97a793e](https://github.com/MustardSeedNetworks/seed/commit/97a793e972b4420fcb6ba02c4979d92858c27d48))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.5.1 ([#2076](https://github.com/MustardSeedNetworks/seed/issues/2076)) ([c297745](https://github.com/MustardSeedNetworks/seed/commit/c297745c2c5f19b80daa74ba95523f94258f867f))
* **deps:** update module github.com/showwin/speedtest-go to v1.8.1 ([#2043](https://github.com/MustardSeedNetworks/seed/issues/2043)) ([d55c988](https://github.com/MustardSeedNetworks/seed/commit/d55c988e7945462a948184a966b7183867c996c7))
* **deps:** update module github.com/showwin/speedtest-go to v1.8.2 ([#2083](https://github.com/MustardSeedNetworks/seed/issues/2083)) ([f6761aa](https://github.com/MustardSeedNetworks/seed/commit/f6761aaf014637657d089dbae5b5ebbaf02ab9bb))
* **deps:** update module github.com/stretchr/testify to v1.12.0 ([#1926](https://github.com/MustardSeedNetworks/seed/issues/1926)) ([b343797](https://github.com/MustardSeedNetworks/seed/commit/b343797fd253c9faa42427a23e6403d83b441125))
* **deps:** update module github.com/stretchr/testify to v1.12.1 ([#1970](https://github.com/MustardSeedNetworks/seed/issues/1970)) ([b190b47](https://github.com/MustardSeedNetworks/seed/commit/b190b47adeee6c488380eb1efecf24f210dd7b0d))
* **deps:** update module modernc.org/sqlite to v1.57.0 ([#1967](https://github.com/MustardSeedNetworks/seed/issues/1967)) ([dd8f0d3](https://github.com/MustardSeedNetworks/seed/commit/dd8f0d32885ff8f0f25c58d9daebd9b2ce7eb228))
* **dhcp:** resolve the interface name before it reaches the lease-file path ([#2231](https://github.com/MustardSeedNetworks/seed/issues/2231)) ([d92d570](https://github.com/MustardSeedNetworks/seed/commit/d92d570a1ae422b1c8fbf691ac9155371761e9ef)), closes [#2230](https://github.com/MustardSeedNetworks/seed/issues/2230)
* **discovery:** decode LLDP and CDP on 802.1Q trunks ([#1923](https://github.com/MustardSeedNetworks/seed/issues/1923)) ([49bbb09](https://github.com/MustardSeedNetworks/seed/commit/49bbb095484e669104e84fff15e4fca15ceea054)), closes [#1922](https://github.com/MustardSeedNetworks/seed/issues/1922)
* **discovery:** format LLDP chassis and port ids by their subtype ([#2289](https://github.com/MustardSeedNetworks/seed/issues/2289)) ([c4e2507](https://github.com/MustardSeedNetworks/seed/commit/c4e25075266d48ba9ca614e66b6883866af9effe)), closes [#1932](https://github.com/MustardSeedNetworks/seed/issues/1932)
* **discovery:** parse the real EDP header, not an invented one ([#1938](https://github.com/MustardSeedNetworks/seed/issues/1938)) ([68f08e2](https://github.com/MustardSeedNetworks/seed/commit/68f08e2a22b7db1ba8eed145dd2e517100cab060)), closes [#1937](https://github.com/MustardSeedNetworks/seed/issues/1937)
* **discovery:** read the IPv6 neighbour table on macOS ([#2271](https://github.com/MustardSeedNetworks/seed/issues/2271)) ([c9af7bc](https://github.com/MustardSeedNetworks/seed/commit/c9af7bc1bc0ba693498a4a96b22ef8ae717c31aa)), closes [#2089](https://github.com/MustardSeedNetworks/seed/issues/2089)
* **discovery:** read the macOS IPv4 neighbour cache ([#2341](https://github.com/MustardSeedNetworks/seed/issues/2341)) ([0dc43f4](https://github.com/MustardSeedNetworks/seed/commit/0dc43f46af81219f8490e20dfd9bbe769a0a9db5))
* **discovery:** read the real IPv6 neighbour table on Windows ([#2270](https://github.com/MustardSeedNetworks/seed/issues/2270)) ([dcaa6af](https://github.com/MustardSeedNetworks/seed/commit/dcaa6afb6124f062f2cb857332db9c9ff1e90b2e)), closes [#2174](https://github.com/MustardSeedNetworks/seed/issues/2174)
* **discovery:** stop closing the L2 capture at the moment it matters ([#2324](https://github.com/MustardSeedNetworks/seed/issues/2324)) ([8ad9d62](https://github.com/MustardSeedNetworks/seed/commit/8ad9d622e56c92b8df7093c37faf00f02bd96377)), closes [#323](https://github.com/MustardSeedNetworks/seed/issues/323)
* **e2e:** assert the login error, not any alert ([#2360](https://github.com/MustardSeedNetworks/seed/issues/2360)) ([91d97d7](https://github.com/MustardSeedNetworks/seed/commit/91d97d733f9a50c61a9ef653cd5d11331b0f255e)), closes [#2359](https://github.com/MustardSeedNetworks/seed/issues/2359)
* **e2e:** navigate instead of reloading in the auth-persistence test ([#2312](https://github.com/MustardSeedNetworks/seed/issues/2312)) ([a76c667](https://github.com/MustardSeedNetworks/seed/commit/a76c667b8119e36b93d418f5bbdac0e55a8b5c5f))
* **e2e:** reload through the same settle the login path already uses ([#2304](https://github.com/MustardSeedNetworks/seed/issues/2304)) ([735dfcf](https://github.com/MustardSeedNetworks/seed/commit/735dfcf67e900911a3adc6a5f00968f631025edf)), closes [#2285](https://github.com/MustardSeedNetworks/seed/issues/2285)
* **e2e:** repair disableAnimations and drop reloads from theme spec ([#2283](https://github.com/MustardSeedNetworks/seed/issues/2283)) ([81974b1](https://github.com/MustardSeedNetworks/seed/commit/81974b1f3a883f84058168136afd7d59a86aae07))
* **e2e:** stop pointing the local run at a port nothing listens on ([#2250](https://github.com/MustardSeedNetworks/seed/issues/2250)) ([a4e8c5a](https://github.com/MustardSeedNetworks/seed/commit/a4e8c5acc881cb7dbfedf4d5d2e12b6c4fdf1597))
* **enumerate:** classify HID as a peripheral, and compute distance correctly ([#2133](https://github.com/MustardSeedNetworks/seed/issues/2133)) ([8599a35](https://github.com/MustardSeedNetworks/seed/commit/8599a35080ce03922013257ae54b7c52b0e814c3))
* **i18n:** assert exact pins instead of a hardcoded version target ([#2061](https://github.com/MustardSeedNetworks/seed/issues/2061)) ([05533b9](https://github.com/MustardSeedNetworks/seed/commit/05533b9232c7eca500a55e1cec1f8947617bd4ae))
* **i18n:** drop --ratchet and fix everything it was hiding ([#2067](https://github.com/MustardSeedNetworks/seed/issues/2067)) ([40922ea](https://github.com/MustardSeedNetworks/seed/commit/40922ea4d04e0e4fcf738060b381de267da3ea81))
* **i18n:** fail the key gate on any finding, and see &lt;Trans&gt; keys ([#2086](https://github.com/MustardSeedNetworks/seed/issues/2086)) ([091e6ef](https://github.com/MustardSeedNetworks/seed/commit/091e6eff776ebe5f8f08b9987a07514ff5033475)), closes [#2085](https://github.com/MustardSeedNetworks/seed/issues/2085)
* **i18n:** localize the last 48 hardcoded strings and make the check block ([#2079](https://github.com/MustardSeedNetworks/seed/issues/2079)) ([a3b1188](https://github.com/MustardSeedNetworks/seed/commit/a3b11889452de849a367b2b00407dba9981a3655))
* **i18n:** use semgrep for the fallback rules instead of grep ([#2074](https://github.com/MustardSeedNetworks/seed/issues/2074)) ([f903075](https://github.com/MustardSeedNetworks/seed/commit/f90307538da1439be52bb7a34ad16db627deeca1))
* **iperf:** reap the child a failed server start kills, and test the manager ([#2239](https://github.com/MustardSeedNetworks/seed/issues/2239)) ([45de564](https://github.com/MustardSeedNetworks/seed/commit/45de564c33f76269a4c54ab302ae2ce00b99b26d))
* **iperf:** stop a stale monitor clearing the restarted server's status ([#2259](https://github.com/MustardSeedNetworks/seed/issues/2259)) ([8aa1cd1](https://github.com/MustardSeedNetworks/seed/commit/8aa1cd1129c985ab8a2590424967e1aebe9d0f43))
* **license:** delete eight catalogue strings with no boundary behind them ([#2350](https://github.com/MustardSeedNetworks/seed/issues/2350)) ([850bbff](https://github.com/MustardSeedNetworks/seed/commit/850bbff77740f4921fdbc76bc13047ed321a8626))
* **license:** remove vaporware features from the Pro catalog ([#1761](https://github.com/MustardSeedNetworks/seed/issues/1761)) ([f5533b1](https://github.com/MustardSeedNetworks/seed/commit/f5533b1443dfcaaaf3b3d2b94112704af6040056))
* **license:** stop selling three features nobody can reach, and gate the PDF ([#2348](https://github.com/MustardSeedNetworks/seed/issues/2348)) ([85f91a1](https://github.com/MustardSeedNetworks/seed/commit/85f91a1465ceed8059447de76907b72a7a31014a)), closes [#2327](https://github.com/MustardSeedNetworks/seed/issues/2327)
* **lint:** align local golangci-lint with the version CI runs ([#1888](https://github.com/MustardSeedNetworks/seed/issues/1888)) ([9038f12](https://github.com/MustardSeedNetworks/seed/commit/9038f121dee107e943980a3916c86163b966ae0b))
* **lint:** scope Biome's dist, build and coverage excludes to where they land ([#1980](https://github.com/MustardSeedNetworks/seed/issues/1980)) ([36c309c](https://github.com/MustardSeedNetworks/seed/commit/36c309c9cf404dc94d883c3984d2d1e529fec5b4))
* **netif:** accept every netmask form, and roll back a partial apply ([#2132](https://github.com/MustardSeedNetworks/seed/issues/2132)) ([14a1323](https://github.com/MustardSeedNetworks/seed/commit/14a13231080ffd081954ba38bb26e065069d6e17))
* **network:** return and render the host's real DNS servers ([#2288](https://github.com/MustardSeedNetworks/seed/issues/2288)) ([da4d161](https://github.com/MustardSeedNetworks/seed/commit/da4d161f156fc6b3a7494c92d7ee6f6c48d91b85))
* **polling:** fail closed at the SNMP dialer, not just at the resolver ([#1977](https://github.com/MustardSeedNetworks/seed/issues/1977)) ([7fb42ab](https://github.com/MustardSeedNetworks/seed/commit/7fb42abd60b9d8ac0d691db315f650e1414c52b2)), closes [#1798](https://github.com/MustardSeedNetworks/seed/issues/1798)
* **polling:** scope SNMP credential reads to the target's client ([#1971](https://github.com/MustardSeedNetworks/seed/issues/1971)) ([0ec99c2](https://github.com/MustardSeedNetworks/seed/commit/0ec99c2c29cc9867b6693975ccc7872c8ca56855))
* **probe:** seed factory health-check targets on first run ([#1646](https://github.com/MustardSeedNetworks/seed/issues/1646)) ([4283b6e](https://github.com/MustardSeedNetworks/seed/commit/4283b6e228851c4e201db7799c556be1c4de49a1))
* **release:** harden release supply chain ([#1827](https://github.com/MustardSeedNetworks/seed/issues/1827)) ([7e0f617](https://github.com/MustardSeedNetworks/seed/commit/7e0f617c703ecc37a9051598da18270ecee55284))
* **release:** keep Syft outside checkout ([#1825](https://github.com/MustardSeedNetworks/seed/issues/1825)) ([b2d38de](https://github.com/MustardSeedNetworks/seed/commit/b2d38dedf8baa7faebeedb231432588dd9885174))
* **release:** run Syft installation under Bash ([#1803](https://github.com/MustardSeedNetworks/seed/issues/1803)) ([5dc0f5c](https://github.com/MustardSeedNetworks/seed/commit/5dc0f5c016fc278e04ad5351160073d3ab1501cb))
* **release:** skip apt when the build toolchain is already present ([#1881](https://github.com/MustardSeedNetworks/seed/issues/1881)) ([8669da4](https://github.com/MustardSeedNetworks/seed/commit/8669da4db02fc9d6f79207808a4af40153f77fd9))
* **release:** stop requesting an App permission that is not granted ([#1866](https://github.com/MustardSeedNetworks/seed/issues/1866)) ([5f01cbb](https://github.com/MustardSeedNetworks/seed/commit/5f01cbb5456f6048ff6655321d8cb9e910694a50))
* **release:** synchronize Seed version metadata ([#1824](https://github.com/MustardSeedNetworks/seed/issues/1824)) ([9925f88](https://github.com/MustardSeedNetworks/seed/commit/9925f8804ee6b2e3edb262528b3d27e8b8fcb384))
* **reporting:** parse created_at instead of scanning a string into time.Time ([#2149](https://github.com/MustardSeedNetworks/seed/issues/2149)) ([35c946f](https://github.com/MustardSeedNetworks/seed/commit/35c946fe4e6692fb3be18a44af1e42ec49a39510)), closes [#2148](https://github.com/MustardSeedNetworks/seed/issues/2148) [#1261](https://github.com/MustardSeedNetworks/seed/issues/1261)
* **reporting:** query columns that exist, and stop dropping rows in silence ([#2153](https://github.com/MustardSeedNetworks/seed/issues/2153)) ([7df918b](https://github.com/MustardSeedNetworks/seed/commit/7df918b7a5d95dc5e016af426e318bcd40cf2e40)), closes [#2151](https://github.com/MustardSeedNetworks/seed/issues/2151)
* **security:** bump Go 1.26.5 and gate Trivy SARIF ([#1747](https://github.com/MustardSeedNetworks/seed/issues/1747)) ([77378ed](https://github.com/MustardSeedNetworks/seed/commit/77378ed496106a14aa0565d121afde790530dd68))
* **security:** bump Go to 1.26.6 for seven reachable stdlib CVEs ([#1822](https://github.com/MustardSeedNetworks/seed/issues/1822)) ([f6bfe65](https://github.com/MustardSeedNetworks/seed/commit/f6bfe654596bf81ffa72547b897a30e248f0eb64))
* **security:** resolve CodeQL alerts (allocation caps, TLS inspect, secure RNG) ([#1728](https://github.com/MustardSeedNetworks/seed/issues/1728)) ([2a39e22](https://github.com/MustardSeedNetworks/seed/commit/2a39e22a6ae93d6e00843689e9bd1cdd4d887092))
* **system:** make the health caches real, so /api/system/health stops leaking threads ([#2123](https://github.com/MustardSeedNetworks/seed/issues/2123)) ([021c56f](https://github.com/MustardSeedNetworks/seed/commit/021c56f3487b4127f6dfb802a7792c330ff0ec89))
* **test:** give the airspace fixture the BSSView field it claims to have ([#1985](https://github.com/MustardSeedNetworks/seed/issues/1985)) ([ca893a2](https://github.com/MustardSeedNetworks/seed/commit/ca893a2af04f27f7968b4f17c0f17cefa5a6900f)), closes [#1984](https://github.com/MustardSeedNetworks/seed/issues/1984)
* **test:** run the React Compiler in vitest, so tests exercise what ships ([#1995](https://github.com/MustardSeedNetworks/seed/issues/1995)) ([421beef](https://github.com/MustardSeedNetworks/seed/commit/421beeffd424a5ee7d999f26573a2b7b6f667bc4))
* **test:** stop the axe helper silently skipping rules it cannot evaluate ([#2098](https://github.com/MustardSeedNetworks/seed/issues/2098)) ([611607d](https://github.com/MustardSeedNetworks/seed/commit/611607d74afc6b6a2daeeb87e6d9b3cad1e73c03)), closes [#2051](https://github.com/MustardSeedNetworks/seed/issues/2051)
* **tls:** remove ACME and plaintext serving ([#1804](https://github.com/MustardSeedNetworks/seed/issues/1804)) ([4255ea1](https://github.com/MustardSeedNetworks/seed/commit/4255ea1fe7d324a4c6e4dcec10fe8aa5b4a48a33))
* **ts:** typecheck the test files, and fix the 39 errors that surfaced ([#2094](https://github.com/MustardSeedNetworks/seed/issues/2094)) ([da02764](https://github.com/MustardSeedNetworks/seed/commit/da027647ebdc3f7295fd2222d559e8f6c4c4f14d)), closes [#1946](https://github.com/MustardSeedNetworks/seed/issues/1946)
* **ui,auth:** stop the auto-401 handler from re-invalidating a session it didn't own ([#2423](https://github.com/MustardSeedNetworks/seed/issues/2423)) ([39ea99e](https://github.com/MustardSeedNetworks/seed/commit/39ea99e3e41d4bb3d00e6a5c52a7ebe56a0f9d0d)), closes [#2422](https://github.com/MustardSeedNetworks/seed/issues/2422)
* **ui,auth:** unbrick MFA login and route every mutating call through the CSRF client ([#2392](https://github.com/MustardSeedNetworks/seed/issues/2392)) ([4cfcbd0](https://github.com/MustardSeedNetworks/seed/commit/4cfcbd0d3879eacb971b3b412e97db3f3fdaed30))
* **ui:** close SEED_UI_ARCH_PLAN D-batch — distinct brand green (L1) + profile entry points (VL1) + on-brand AA (VL2) ([#1680](https://github.com/MustardSeedNetworks/seed/issues/1680)) ([af1e7d1](https://github.com/MustardSeedNetworks/seed/commit/af1e7d1496b965f3c507df7fa9cd6c8af3d7b35e))
* **ui:** default RecordRow to unknown state, not ok ([#1962](https://github.com/MustardSeedNetworks/seed/issues/1962)) ([a4ed6a1](https://github.com/MustardSeedNetworks/seed/commit/a4ed6a1eb6d063e054ad7e4c174be047c83f232f))
* **ui:** gate the SSO panel and the Wi-Fi connection controls by role ([#2298](https://github.com/MustardSeedNetworks/seed/issues/2298)) ([745ce03](https://github.com/MustardSeedNetworks/seed/commit/745ce034bda52cc840b6d4e71000411213186786))
* **ui:** guard the vulnerabilities dereference in the details modal ([#2202](https://github.com/MustardSeedNetworks/seed/issues/2202)) ([6c735c2](https://github.com/MustardSeedNetworks/seed/commit/6c735c2a8aaf01897b952b9501bc3d2ec5568da2)), closes [#2201](https://github.com/MustardSeedNetworks/seed/issues/2201)
* **ui:** implement the WebAuthn ceremony, so "Add a passkey" enrols something ([#2398](https://github.com/MustardSeedNetworks/seed/issues/2398)) ([82ba8d1](https://github.com/MustardSeedNetworks/seed/commit/82ba8d160c25b60cbc74b0d8f1277970704b3d65)), closes [#2391](https://github.com/MustardSeedNetworks/seed/issues/2391)
* **ui:** let a whole-page absence fill the page instead of one grid cell ([#1978](https://github.com/MustardSeedNetworks/seed/issues/1978)) ([802dc3a](https://github.com/MustardSeedNetworks/seed/commit/802dc3aee73dda598fec8f6398b4e34c0e725175))
* **ui:** restore the fractional spacing classes [#2297](https://github.com/MustardSeedNetworks/seed/issues/2297) corrupted ([#2316](https://github.com/MustardSeedNetworks/seed/issues/2316)) ([2d9b327](https://github.com/MustardSeedNetworks/seed/commit/2d9b32726ed235338f74069182be2ea8cc824130))
* **ui:** send the CSRF token on report generate and delete, and ratchet raw fetch ([#2390](https://github.com/MustardSeedNetworks/seed/issues/2390)) ([1f10fcc](https://github.com/MustardSeedNetworks/seed/commit/1f10fcc916c5e2fecb68792b5d2e19ce6b8cfa3b)), closes [#2389](https://github.com/MustardSeedNetworks/seed/issues/2389)
* **ui:** show a viewer one explanation instead of an unreadable drawer ([#2308](https://github.com/MustardSeedNetworks/seed/issues/2308)) ([7fab154](https://github.com/MustardSeedNetworks/seed/commit/7fab154c6d93121b3c8e86ea71c01101073cf866))
* **ui:** stop NaN and Infinity reaching the screen as text ([#2268](https://github.com/MustardSeedNetworks/seed/issues/2268)) ([4c5ff0d](https://github.com/MustardSeedNetworks/seed/commit/4c5ff0deca82108b66f36a4851c9949e3e63026b)), closes [#775](https://github.com/MustardSeedNetworks/seed/issues/775)
* **ui:** stop RoleProvider and LicenseProvider fetching before authentication ([#2426](https://github.com/MustardSeedNetworks/seed/issues/2426)) ([0882fb7](https://github.com/MustardSeedNetworks/seed/commit/0882fb7ec4554ab1ec5bc8341e3ec18bcc1b9c10))
* **ui:** surface a failed device scan instead of reverting the card ([#2418](https://github.com/MustardSeedNetworks/seed/issues/2418)) ([dc4feab](https://github.com/MustardSeedNetworks/seed/commit/dc4feabbf7b3918646bff4de848ac6c4a8f4d68d)), closes [#2394](https://github.com/MustardSeedNetworks/seed/issues/2394)
* **vlan:** stop reporting success for VLAN work macOS never performs ([#2078](https://github.com/MustardSeedNetworks/seed/issues/2078)) ([620b43b](https://github.com/MustardSeedNetworks/seed/commit/620b43b25672e188163154181a02e815d1039f52))
* **vuln:** extract versions programmatically instead of per-vendor regexes ([#2128](https://github.com/MustardSeedNetworks/seed/issues/2128)) ([23a354c](https://github.com/MustardSeedNetworks/seed/commit/23a354c620353a8c2b2acde71027a26fb55c351d))
* **wifi:** launch the helper through LaunchServices, not by path ([#2081](https://github.com/MustardSeedNetworks/seed/issues/2081)) ([90bdc37](https://github.com/MustardSeedNetworks/seed/commit/90bdc37ac9b3fb3a3fd096570b8c22e6d8953047))


### Code Refactoring

* **alerts:** relocate Alert/Rule/ListenerEvent rows to domain pkgs, make persistence-free (WS-B) ([#1676](https://github.com/MustardSeedNetworks/seed/issues/1676)) ([0323857](https://github.com/MustardSeedNetworks/seed/commit/0323857e9d56274430e766e76e3790415ed93b4a))
* **anomaly:** converge producers onto one server-owned engine (ADR-0029 P2+P3) ([#1652](https://github.com/MustardSeedNetworks/seed/issues/1652)) ([58007b4](https://github.com/MustardSeedNetworks/seed/commit/58007b4c36b3bbb011712901f52ed178b2aac6c8))
* **anomaly:** source on detection + source-scoped prune (ADR-0029 P1) ([#1651](https://github.com/MustardSeedNetworks/seed/issues/1651)) ([21dc576](https://github.com/MustardSeedNetworks/seed/commit/21dc576d5cdc573ce64128230615175278bff469))
* **api:** finish the profiles handler strangle (ADR-0020, WS-A11c) ([#1669](https://github.com/MustardSeedNetworks/seed/issues/1669)) ([c92f82b](https://github.com/MustardSeedNetworks/seed/commit/c92f82b865c1881b4dda210bef3ab07c0f81e657))
* **api:** route the config-read/write residuals through use-cases (ADR-0020, WS-A11a) ([#1665](https://github.com/MustardSeedNetworks/seed/issues/1665)) ([50d92e5](https://github.com/MustardSeedNetworks/seed/commit/50d92e5a89cc4ba7ef10db8691edbd3876bcf462))
* **api:** strangle alert inbox into a use-case (ADR-0020, WS-A8) ([#1662](https://github.com/MustardSeedNetworks/seed/issues/1662)) ([c25d4cf](https://github.com/MustardSeedNetworks/seed/commit/c25d4cf20fe0f1db1dfe8c8e443f42996e5a209d))
* **api:** strangle config backup/restore into a use-case (ADR-0020, WS-A9) ([#1663](https://github.com/MustardSeedNetworks/seed/issues/1663)) ([5460177](https://github.com/MustardSeedNetworks/seed/commit/54601779883293399a0472a98be3e78463b0f799))
* **api:** strangle device-discovery settings into a use-case (ADR-0020, WS-A1) ([#1655](https://github.com/MustardSeedNetworks/seed/issues/1655)) ([f39f91e](https://github.com/MustardSeedNetworks/seed/commit/f39f91e45d81fd13f26758f52d0a366edd1e3220))
* **api:** strangle diagnostic export into a use-case (ADR-0020, WS-A10) ([#1664](https://github.com/MustardSeedNetworks/seed/issues/1664)) ([b1774de](https://github.com/MustardSeedNetworks/seed/commit/b1774de2d1963efa22e21511783cc7d617808ac8))
* **api:** strangle health-checks settings into a use-case (ADR-0020, WS-A4) ([#1658](https://github.com/MustardSeedNetworks/seed/issues/1658)) ([6967217](https://github.com/MustardSeedNetworks/seed/commit/696721726d007f55b6a596b86e7f2ecfbc581a4e))
* **api:** strangle main settings into a use-case (ADR-0020, WS-A2) ([#1656](https://github.com/MustardSeedNetworks/seed/issues/1656)) ([c9f16ce](https://github.com/MustardSeedNetworks/seed/commit/c9f16cefacc7415254b49c5c3894e3a0b8ce950e))
* **api:** strangle polling-targets CRUD into a use-case (ADR-0020, WS-A7) ([#1661](https://github.com/MustardSeedNetworks/seed/issues/1661)) ([3640352](https://github.com/MustardSeedNetworks/seed/commit/364035220a43b59357a5716e12bf514aae3f9a6a))
* **api:** strangle security settings into a use-case + fix SNMP deadlock (ADR-0020, WS-A3) ([#1657](https://github.com/MustardSeedNetworks/seed/issues/1657)) ([7146550](https://github.com/MustardSeedNetworks/seed/commit/714655090163ec6fe53fd43e9c97cc94ff479929))
* **api:** strangle the last residual handler config/db reaches (ADR-0020, WS-A) ([#1671](https://github.com/MustardSeedNetworks/seed/issues/1671)) ([ba8d183](https://github.com/MustardSeedNetworks/seed/commit/ba8d183ba3d0adcdae92314900526dc763c4d39e))
* **api:** strangle the log query into a use-case (ADR-0020, WS-A11b) ([#1668](https://github.com/MustardSeedNetworks/seed/issues/1668)) ([9e22a05](https://github.com/MustardSeedNetworks/seed/commit/9e22a0516eea99a31ed116b895b4824f9f3f7f18))
* **api:** strangle topology read endpoints into a use-case (ADR-0020, WS-A6) ([#1660](https://github.com/MustardSeedNetworks/seed/issues/1660)) ([b306028](https://github.com/MustardSeedNetworks/seed/commit/b30602829e09df79d561e39fedb0a3dffd7abade))
* **api:** strangle vulnerability-scanner settings into the security use-case (ADR-0020, WS-A5) ([#1659](https://github.com/MustardSeedNetworks/seed/issues/1659)) ([1d0d33e](https://github.com/MustardSeedNetworks/seed/commit/1d0d33edf428950482953cec542b4bb9b7c7299f))
* **ci:** add domain-purity depguard rules for six capability packages (WS-C4) ([#1697](https://github.com/MustardSeedNetworks/seed/issues/1697)) ([134e9eb](https://github.com/MustardSeedNetworks/seed/commit/134e9ebd57c7fb54c09081c2fd0bed7a774deb4d))
* **ci:** empty the json-casing baseline; exempt external adapters by marker (ADR-0010 revised) ([#1684](https://github.com/MustardSeedNetworks/seed/issues/1684)) ([1df12dd](https://github.com/MustardSeedNetworks/seed/commit/1df12dd6c5a80fd8a9ade6b746aea8aabbe0be66))
* **csrf:** back CSRF with foundation module; converge keying to sha256(bearer) ([#1755](https://github.com/MustardSeedNetworks/seed/issues/1755)) ([db4dd31](https://github.com/MustardSeedNetworks/seed/commit/db4dd31954137650026e9823c8431b91663c84e4))
* **database:** canonicalize SNMP device credentials ([#1998](https://github.com/MustardSeedNetworks/seed/issues/1998)) ([ad11d26](https://github.com/MustardSeedNetworks/seed/commit/ad11d260ed5ab938b67c2390eafd4884e220c874))
* **database:** decompose the discovery repository god-file by entity (WS-D) ([#1702](https://github.com/MustardSeedNetworks/seed/issues/1702)) ([57e1fbe](https://github.com/MustardSeedNetworks/seed/commit/57e1fbe40c031584e0d32cac9eb6c381416aa473))
* decompose four WS-D god-files by role (arp, users, snmp, engine) ([#1709](https://github.com/MustardSeedNetworks/seed/issues/1709)) ([cb8e937](https://github.com/MustardSeedNetworks/seed/commit/cb8e9375184d9e8881a1bb8465abcd020d19b12f))
* decompose seven more WS-D god-files by role (database, alerts, registry, netif, iperf installer) ([#1710](https://github.com/MustardSeedNetworks/seed/issues/1710)) ([ec72335](https://github.com/MustardSeedNetworks/seed/commit/ec723354cd0271bb704730784cce1556aa1c7ba3))
* **dhcp:** split lease-file parsing out of the dhcp god-file (WS-D) ([#1700](https://github.com/MustardSeedNetworks/seed/issues/1700)) ([d4c7680](https://github.com/MustardSeedNetworks/seed/commit/d4c76808c3e747ea8e94cc1a0726211d1acbe15e))
* **discovery:** decompose the fingerprint god-file by role (WS-D) ([#1708](https://github.com/MustardSeedNetworks/seed/issues/1708)) ([b90b0e2](https://github.com/MustardSeedNetworks/seed/commit/b90b0e26bed21434497c3edaea1a6bb77edef93e))
* **discovery:** decompose the traceroute god-file by protocol (WS-D) ([#1705](https://github.com/MustardSeedNetworks/seed/issues/1705)) ([05fccd7](https://github.com/MustardSeedNetworks/seed/commit/05fccd76ef4b15dcef67b17fe1bb4d481f0b5b9f))
* **health:** make health surface persistence-free (WS-B) ([#1678](https://github.com/MustardSeedNetworks/seed/issues/1678)) ([3215b97](https://github.com/MustardSeedNetworks/seed/commit/3215b97f13640d680083445865add9d5b27fcd16))
* **iperf:** decompose the iperf god-file by role (WS-D) ([#1706](https://github.com/MustardSeedNetworks/seed/issues/1706)) ([62db623](https://github.com/MustardSeedNetworks/seed/commit/62db62346e008343e74d02b7849c1c82013b1aa8))
* **license:** consume shared foundation module for license core ([#1753](https://github.com/MustardSeedNetworks/seed/issues/1753)) ([f35f069](https://github.com/MustardSeedNetworks/seed/commit/f35f0697017aa657c9530ace59996a6d148029fd))
* **polling:** relocate PollingTarget to domain pkg + orchestrator ports, make persistence-free (WS-B) ([#1675](https://github.com/MustardSeedNetworks/seed/issues/1675)) ([74c4162](https://github.com/MustardSeedNetworks/seed/commit/74c4162e637d459ad2be551b13e49e0489796b2c))
* **polling:** separate scheduler and tenant-scoped management seams ([#1996](https://github.com/MustardSeedNetworks/seed/issues/1996)) ([1cf668c](https://github.com/MustardSeedNetworks/seed/commit/1cf668c91db314438502ef985e03c2757acbcbba))
* **probe:** narrow persistence port to domain types (WS-B1) ([#1672](https://github.com/MustardSeedNetworks/seed/issues/1672)) ([e07d928](https://github.com/MustardSeedNetworks/seed/commit/e07d9285c75763bdd12bc59b3c59f10a06b6a4bb))
* **reporting:** lift the statistical primitives, drop the package ([#2139](https://github.com/MustardSeedNetworks/seed/issues/2139)) ([2aede4d](https://github.com/MustardSeedNetworks/seed/commit/2aede4d7132fe99e3e873eb9c9c394ed8c9e51d8))
* **retention:** relocate rollup SQL adapters to internal/database (WS-B5) ([#1677](https://github.com/MustardSeedNetworks/seed/issues/1677)) ([7370c51](https://github.com/MustardSeedNetworks/seed/commit/7370c515dfd01046fd9c666a4a9a2c73c1edca34))
* **settings:** decompose the management god-file by role (WS-D) ([#1699](https://github.com/MustardSeedNetworks/seed/issues/1699)) ([54b3399](https://github.com/MustardSeedNetworks/seed/commit/54b33993b3a6553c525855a26abce9fe2474cd78))
* **snmp:** collapse fourteen copies of the credential sweep ([#2117](https://github.com/MustardSeedNetworks/seed/issues/2117)) ([a13fba0](https://github.com/MustardSeedNetworks/seed/commit/a13fba068aa5abe21af328a7639c2954738f7cc4))
* **snmp:** decompose the interface god-file by query area (WS-D) ([#1701](https://github.com/MustardSeedNetworks/seed/issues/1701)) ([cdbbc18](https://github.com/MustardSeedNetworks/seed/commit/cdbbc1828be47086d87f569761a7397402ec273d))
* **survey:** decompose the report god-file by role (WS-D) ([#1703](https://github.com/MustardSeedNetworks/seed/issues/1703)) ([b19db25](https://github.com/MustardSeedNetworks/seed/commit/b19db25c085437971690df31a103daa5f1869926))
* **survey:** decompose the survey manager god-file by role (WS-D) ([#1704](https://github.com/MustardSeedNetworks/seed/issues/1704)) ([c06374a](https://github.com/MustardSeedNetworks/seed/commit/c06374a2641f881582e3245220dba2df66b9aaf6))
* **topology:** adopt the List + detail archetype ([#1973](https://github.com/MustardSeedNetworks/seed/issues/1973)) ([9017b27](https://github.com/MustardSeedNetworks/seed/commit/9017b2704187415b900ee4242dcdcfb8f6dfebd7))
* **topology:** relocate row types to domain pkgs, make persistence-free (WS-B) ([#1673](https://github.com/MustardSeedNetworks/seed/issues/1673)) ([e768fcc](https://github.com/MustardSeedNetworks/seed/commit/e768fcc7b884fd387b87faf46a799ca4740f7256))
* **ui:** delete the dead card type model and settle the status vocabulary ([#1953](https://github.com/MustardSeedNetworks/seed/issues/1953)) ([ba21e98](https://github.com/MustardSeedNetworks/seed/commit/ba21e98bbdea94e32dcbfa96602ca35322986bbe))
* **ui:** function-first sidebar nav IA, retire botanical metaphor (M1, [#1452](https://github.com/MustardSeedNetworks/seed/issues/1452)) ([#1681](https://github.com/MustardSeedNetworks/seed/issues/1681)) ([546d937](https://github.com/MustardSeedNetworks/seed/commit/546d93724dd5f26a7ba984b32a0923bc61fe1ff2))
* **vuln:** decompose the scanner god-file by role (WS-D) ([#1707](https://github.com/MustardSeedNetworks/seed/issues/1707)) ([2701fef](https://github.com/MustardSeedNetworks/seed/commit/2701fefb81f63ea051e664f0688dda0dc5ecc2f9))
* **wifi:** remove survey API runtime and survey_samples table ([#1934](https://github.com/MustardSeedNetworks/seed/issues/1934)) ([5736509](https://github.com/MustardSeedNetworks/seed/commit/573650946f8fac17cb63d8572df77c367461f6ce))


### Documentation

* **adr-0010:** revise to pure boundary mapping — wire is 100% camelCase, no exceptions ([#1683](https://github.com/MustardSeedNetworks/seed/issues/1683)) ([0259e3d](https://github.com/MustardSeedNetworks/seed/commit/0259e3d39c94e60887446307f33487e02fc6cde1))
* **adr:** design daily rollups for the anomaly store (ADR-0028) ([#1649](https://github.com/MustardSeedNetworks/seed/issues/1649)) ([1150b81](https://github.com/MustardSeedNetworks/seed/commit/1150b8144ff471aa7534648dbf8172c3ba5baea6))
* **adr:** record that syscalls are preferred over shelling out ([#2277](https://github.com/MustardSeedNetworks/seed/issues/2277)) ([ef839aa](https://github.com/MustardSeedNetworks/seed/commit/ef839aaaaf9025e42e3ec384945621a9b27f4d06))
* **architecture:** add the architecture completion plan (no-shortcuts strangle finish) ([#1654](https://github.com/MustardSeedNetworks/seed/issues/1654)) ([4b189f1](https://github.com/MustardSeedNetworks/seed/commit/4b189f12644392cad33446086d1854d55eed326a))
* **ci:** correct the golangci-lint version CI.md tells you to run ([#2370](https://github.com/MustardSeedNetworks/seed/issues/2370)) ([7dc16ec](https://github.com/MustardSeedNetworks/seed/commit/7dc16ecf2b18168d0b6ae4714f86709499f7997c)), closes [#2369](https://github.com/MustardSeedNetworks/seed/issues/2369)
* **ci:** state which gosec rules gate and which are SARIF-only ([#2413](https://github.com/MustardSeedNetworks/seed/issues/2413)) ([c4a6ae4](https://github.com/MustardSeedNetworks/seed/commit/c4a6ae4d7e72216d5c55871e17807419a6550b51))
* clear the markdown debt that fails the docs gate on any touched file ([#2402](https://github.com/MustardSeedNetworks/seed/issues/2402)) ([b62478a](https://github.com/MustardSeedNetworks/seed/commit/b62478aedba35e2f6403594492300feda97ec06b)), closes [#2401](https://github.com/MustardSeedNetworks/seed/issues/2401)
* describe the product that ships ([#2347](https://github.com/MustardSeedNetworks/seed/issues/2347)) ([0f18e84](https://github.com/MustardSeedNetworks/seed/commit/0f18e84bb9397e2f91595cc0d08fe8d4e9485590)), closes [#2294](https://github.com/MustardSeedNetworks/seed/issues/2294)
* drop Lighthouse from the CI job reference ([#1931](https://github.com/MustardSeedNetworks/seed/issues/1931)) ([ef1b346](https://github.com/MustardSeedNetworks/seed/commit/ef1b34684b9b56ddcae35341c57ef47b8ae7a152)), closes [#1911](https://github.com/MustardSeedNetworks/seed/issues/1911)
* **ws-b:** close B3 — identity is the documented ADR-0024 exception ([#1679](https://github.com/MustardSeedNetworks/seed/issues/1679)) ([2bd9ab6](https://github.com/MustardSeedNetworks/seed/commit/2bd9ab6ccde0436c13ec38c172e5f3525723cb9f))


### Tests

* **api:** drive one session end to end over the production TLS listener ([#2379](https://github.com/MustardSeedNetworks/seed/issues/2379)) ([803b007](https://github.com/MustardSeedNetworks/seed/commit/803b007d0b40de7a5b7bdff0a2ba9601d1cd8353)), closes [#2378](https://github.com/MustardSeedNetworks/seed/issues/2378)
* assert the no-discovery contract instead of skipping it ([#2196](https://github.com/MustardSeedNetworks/seed/issues/2196)) ([8133a92](https://github.com/MustardSeedNetworks/seed/commit/8133a9278d0ac53c8cda00da0d5fdb7c64755612)), closes [#2195](https://github.com/MustardSeedNetworks/seed/issues/2195)
* **dhcp:** replay DHCP OFFER frames through the rogue detector ([#2103](https://github.com/MustardSeedNetworks/seed/issues/2103)) ([7d492e3](https://github.com/MustardSeedNetworks/seed/commit/7d492e3b9985682966b2b86630aa4da425aa016c)), closes [#498](https://github.com/MustardSeedNetworks/seed/issues/498)
* **discovery:** cover the scoping, chunking and copy invariants ([#2278](https://github.com/MustardSeedNetworks/seed/issues/2278)) ([5436959](https://github.com/MustardSeedNetworks/seed/commit/543695934b504e16bec17b4cb9d72e0a409ae698)), closes [#55](https://github.com/MustardSeedNetworks/seed/issues/55)
* **discovery:** cover the socket-free half of the ICMP pinger ([#2101](https://github.com/MustardSeedNetworks/seed/issues/2101)) ([8244d55](https://github.com/MustardSeedNetworks/seed/commit/8244d5525e271150723f34b47bf86ca4ec2b955e)), closes [#211](https://github.com/MustardSeedNetworks/seed/issues/211)
* **discovery:** pin the decoder-to-UI seam, and fix the blank description it exposed ([#2147](https://github.com/MustardSeedNetworks/seed/issues/2147)) ([b0fd38f](https://github.com/MustardSeedNetworks/seed/commit/b0fd38f3daee29db02429f3084ee2ec06edd14ee)), closes [#486](https://github.com/MustardSeedNetworks/seed/issues/486)
* **e2e:** drop duplicated smoke coverage and a test that could not fail ([#1913](https://github.com/MustardSeedNetworks/seed/issues/1913)) ([4f48ce4](https://github.com/MustardSeedNetworks/seed/commit/4f48ce4aa788623be1d95a05c7b93d2266c3c827))
* **e2e:** stop two device-scan tests passing on the capability banner ([#2395](https://github.com/MustardSeedNetworks/seed/issues/2395)) ([c6319d1](https://github.com/MustardSeedNetworks/seed/commit/c6319d139d115976727bec17cd5d6e27ece00717))
* **i18n:** assert real locale copy on the cards an operator reads first ([#2295](https://github.com/MustardSeedNetworks/seed/issues/2295)) ([6289194](https://github.com/MustardSeedNetworks/seed/commit/6289194b1f1b56483bad72bf8ed8c8ca046813de))
* **i18n:** assert real locale copy on the two login-path surfaces ([#2100](https://github.com/MustardSeedNetworks/seed/issues/2100)) ([559a3ec](https://github.com/MustardSeedNetworks/seed/commit/559a3ec05c53bb1dae5b2bca3ae422016815f9ce))
* **i18n:** fail the test that renders an unresolved key ([#2279](https://github.com/MustardSeedNetworks/seed/issues/2279)) ([250ea52](https://github.com/MustardSeedNetworks/seed/commit/250ea527757ae3623167e0a38187e016849f7a09))
* **lldp:** cover the packet decoder, which had no tests at all ([#2143](https://github.com/MustardSeedNetworks/seed/issues/2143)) ([0d40508](https://github.com/MustardSeedNetworks/seed/commit/0d405082148689d06dfa31dd4ff9d64253898214))
* **logging:** pin that log values cannot forge a log entry ([#2122](https://github.com/MustardSeedNetworks/seed/issues/2122)) ([b45d96b](https://github.com/MustardSeedNetworks/seed/commit/b45d96b43d595a9c8fcc4f59ccb8bd010bde0163))
* make Darwin cache test lint-clean ([#1805](https://github.com/MustardSeedNetworks/seed/issues/1805)) ([74297a2](https://github.com/MustardSeedNetworks/seed/commit/74297a2704a5c2576ca9b4b5c9def4a0c4fbe231))
* make end-to-end validation hermetic ([#1786](https://github.com/MustardSeedNetworks/seed/issues/1786)) ([fa4c15b](https://github.com/MustardSeedNetworks/seed/commit/fa4c15b6ae211a4d1a7b4a7b88eb63be3fcb2c1e))
* make the 52 tests that could not fail actually assert something ([#2376](https://github.com/MustardSeedNetworks/seed/issues/2376)) ([3e88abd](https://github.com/MustardSeedNetworks/seed/commit/3e88abdb15ffcd14f87806a343375d921633da06))
* make three unfailable seed tests fail on the behaviour they name ([#2255](https://github.com/MustardSeedNetworks/seed/issues/2255)) ([d2cc826](https://github.com/MustardSeedNetworks/seed/commit/d2cc8263deafb176b1b7691da089e77b7b0e278a))
* **resolve:** cover the mDNS and NetBIOS wire paths ([#2127](https://github.com/MustardSeedNetworks/seed/issues/2127)) ([50ed277](https://github.com/MustardSeedNetworks/seed/commit/50ed277bd1ea3a3c9f82e258b1397b1248e4096f))
* **snmp:** exercise the client against a real net-snmp agent ([#2126](https://github.com/MustardSeedNetworks/seed/issues/2126)) ([939b9f5](https://github.com/MustardSeedNetworks/seed/commit/939b9f5bcfdc15436721ea778cb8586361f61607))
* **snmp:** replay recorded vendor walks through the collector chain ([#2130](https://github.com/MustardSeedNetworks/seed/issues/2130)) ([3f1c425](https://github.com/MustardSeedNetworks/seed/commit/3f1c425ec0c019dd5913ddbc3e0bd26d04c00009))
* **storybook:** gate all passing stories instead of one synthetic story ([#1917](https://github.com/MustardSeedNetworks/seed/issues/1917)) ([a0d2daa](https://github.com/MustardSeedNetworks/seed/commit/a0d2daa11da18f36b24d1d2aea162f025adb1b57))
* **topology:** cover TopologyPage before the archetype refactor touches it ([#1960](https://github.com/MustardSeedNetworks/seed/issues/1960)) ([8c3ac62](https://github.com/MustardSeedNetworks/seed/commit/8c3ac620d1aa9fe699e16be946bf56e2530c6a28))
* turn off Node's unused webstorage global instead of warning per file ([#2219](https://github.com/MustardSeedNetworks/seed/issues/2219)) ([3112d96](https://github.com/MustardSeedNetworks/seed/commit/3112d9666783df389c22ca6e9d36a3fce3bd0354)), closes [#2218](https://github.com/MustardSeedNetworks/seed/issues/2218)
* **ui:** assert the API token panel's copy in both locales ([#2342](https://github.com/MustardSeedNetworks/seed/issues/2342)) ([c4e64f0](https://github.com/MustardSeedNetworks/seed/commit/c4e64f0f896d7036f1bad151de32991759dbbfaa))
* **ui:** gate Storybook interactions and accessibility ([#1802](https://github.com/MustardSeedNetworks/seed/issues/1802)) ([22addfb](https://github.com/MustardSeedNetworks/seed/commit/22addfb0ba66cc8150fc66b07f18ed99d519904a))


### Continuous Integration

* actually evaluate the frontend coverage thresholds ([#2198](https://github.com/MustardSeedNetworks/seed/issues/2198)) ([76545b0](https://github.com/MustardSeedNetworks/seed/commit/76545b08c2003ea6dd7dd574cac215edf1ca3c3b)), closes [#2197](https://github.com/MustardSeedNetworks/seed/issues/2197)
* adopt shared-workflow v1.8.0 ([#2163](https://github.com/MustardSeedNetworks/seed/issues/2163)) ([1ee66df](https://github.com/MustardSeedNetworks/seed/commit/1ee66df4260a44e599c7af77983d6860c2ef7892))
* adopt the flake budget now the auth flake's cause is fixed ([#2194](https://github.com/MustardSeedNetworks/seed/issues/2194)) ([f8d4c7f](https://github.com/MustardSeedNetworks/seed/commit/f8d4c7f5211169366771dd9f41aeecf9ad79c512))
* arm auto-merge on the release PR ([#2412](https://github.com/MustardSeedNetworks/seed/issues/2412)) ([88b82cc](https://github.com/MustardSeedNetworks/seed/commit/88b82cc856c1ff0e1b5e701397027b37ca22c8bd)), closes [#2405](https://github.com/MustardSeedNetworks/seed/issues/2405)
* build and test the darwin path on a macOS runner ([#2060](https://github.com/MustardSeedNetworks/seed/issues/2060)) ([0296e72](https://github.com/MustardSeedNetworks/seed/commit/0296e72314f30290c512bfceb01c42b0250e4860))
* cache Playwright browsers and refresh CI.md ([#1834](https://github.com/MustardSeedNetworks/seed/issues/1834)) ([adc54a5](https://github.com/MustardSeedNetworks/seed/commit/adc54a5dd0b75d9f21e75d442742f825724ffd45))
* collapse the file-size gate to one enforced limit ([#2407](https://github.com/MustardSeedNetworks/seed/issues/2407)) ([bdc5ac5](https://github.com/MustardSeedNetworks/seed/commit/bdc5ac5d3b33e81cae8c59c175ea9315ecd25cbe)), closes [#2406](https://github.com/MustardSeedNetworks/seed/issues/2406)
* compile and test Windows, and delete the dead NDP scaffolding it found ([#2176](https://github.com/MustardSeedNetworks/seed/issues/2176)) ([9c6e724](https://github.com/MustardSeedNetworks/seed/commit/9c6e72464f624eeb16202583cc63bee004afcbbb)), closes [#2175](https://github.com/MustardSeedNetworks/seed/issues/2175)
* cut CI wall-clock and make inert gates enforce ([#1831](https://github.com/MustardSeedNetworks/seed/issues/1831)) ([28d817f](https://github.com/MustardSeedNetworks/seed/commit/28d817f0b90b5dac34bc3694e26c81849da69014))
* **dead-code:** make one step actually gate, on reachability ([#2135](https://github.com/MustardSeedNetworks/seed/issues/2135)) ([93f407a](https://github.com/MustardSeedNetworks/seed/commit/93f407aa2cf83d52775f1ecfa15b203c5e714515))
* decide npm audit outcomes on the JSON verdict, not on prose ([#2417](https://github.com/MustardSeedNetworks/seed/issues/2417)) ([a961c98](https://github.com/MustardSeedNetworks/seed/commit/a961c989729931fdf7e156f87256d83fe803fe05)), closes [#2416](https://github.com/MustardSeedNetworks/seed/issues/2416)
* declare Go tools in go.mod and drop redundant work ([#1883](https://github.com/MustardSeedNetworks/seed/issues/1883)) ([a81f855](https://github.com/MustardSeedNetworks/seed/commit/a81f855a1ed7179bf42cd7e77dadfaed19771acb))
* declare which jobs deliberately do not gate a merge ([#1893](https://github.com/MustardSeedNetworks/seed/issues/1893)) ([f6beb5f](https://github.com/MustardSeedNetworks/seed/commit/f6beb5fcf9dfb8102e44043cf72a509e64e0cde7))
* delete the provenance-backfill release path ([#2235](https://github.com/MustardSeedNetworks/seed/issues/2235)) ([44e6c4c](https://github.com/MustardSeedNetworks/seed/commit/44e6c4c78b32c32fe9c81fa9751b75ef4f51b4bf)), closes [#2234](https://github.com/MustardSeedNetworks/seed/issues/2234)
* drop -short from the race job ([#2142](https://github.com/MustardSeedNetworks/seed/issues/2142)) ([349cba1](https://github.com/MustardSeedNetworks/seed/commit/349cba1a089cf3f230e55a400be571c2d9461156))
* drop Lighthouse ([#1912](https://github.com/MustardSeedNetworks/seed/issues/1912)) ([bacf0b4](https://github.com/MustardSeedNetworks/seed/commit/bacf0b4cce493032cec14bb90a98dba428d2bdcf))
* drop the Codecov upload, keep the local coverage gate ([#2207](https://github.com/MustardSeedNetworks/seed/issues/2207)) ([6639e19](https://github.com/MustardSeedNetworks/seed/commit/6639e19ff4eb84c765b8abd6d5d3a6177d137f3a)), closes [#2206](https://github.com/MustardSeedNetworks/seed/issues/2206)
* enforce banned vocabulary policy ([#1801](https://github.com/MustardSeedNetworks/seed/issues/1801)) ([071b260](https://github.com/MustardSeedNetworks/seed/commit/071b260e08d0f289b1169125ebf1b91b9dea857c))
* exclude G702 from the gosec gate, as G204 already is ([#2414](https://github.com/MustardSeedNetworks/seed/issues/2414)) ([b3de83f](https://github.com/MustardSeedNetworks/seed/commit/b3de83f97f2f809ed4f267d5d805700515843fcb)), closes [#2410](https://github.com/MustardSeedNetworks/seed/issues/2410)
* exempt bots from the issue-title lint ([#2008](https://github.com/MustardSeedNetworks/seed/issues/2008)) ([c82f58d](https://github.com/MustardSeedNetworks/seed/commit/c82f58d102d16ced6206e995c2b2293d06e53c31))
* fail loudly when a SARIF upload fails ([#2187](https://github.com/MustardSeedNetworks/seed/issues/2187)) ([2edef64](https://github.com/MustardSeedNetworks/seed/commit/2edef64cd678bdf8891f184de1906b113d8b75bb)), closes [#2186](https://github.com/MustardSeedNetworks/seed/issues/2186)
* fail the build on open High CodeQL alerts ([#2237](https://github.com/MustardSeedNetworks/seed/issues/2237)) ([c8c6c22](https://github.com/MustardSeedNetworks/seed/commit/c8c6c22ecc551237aa8f52a606df4626b2171d16)), closes [#2236](https://github.com/MustardSeedNetworks/seed/issues/2236)
* fail the nightly SNMP suite when it tests nothing ([#2211](https://github.com/MustardSeedNetworks/seed/issues/2211)) ([a195d4d](https://github.com/MustardSeedNetworks/seed/commit/a195d4dde8b900765e6503abc5ff2a89bbab70c4)), closes [#2210](https://github.com/MustardSeedNetworks/seed/issues/2210)
* fix the dead-code counter, drop an ineffective cache, stop passing on no tests ([#2169](https://github.com/MustardSeedNetworks/seed/issues/2169)) ([c8646a8](https://github.com/MustardSeedNetworks/seed/commit/c8646a81e0566b8d910b44471c11081b754ccd79))
* give each main commit its own concurrency group ([#2357](https://github.com/MustardSeedNetworks/seed/issues/2357)) ([80dc220](https://github.com/MustardSeedNetworks/seed/commit/80dc2206fca64368a7bc83fb30817be8a66baa8e)), closes [#2356](https://github.com/MustardSeedNetworks/seed/issues/2356)
* **governance:** exempt release-please PRs from human PR-body template ([#1741](https://github.com/MustardSeedNetworks/seed/issues/1741)) ([e083074](https://github.com/MustardSeedNetworks/seed/commit/e083074a5012085b678f451f8fa5a8c55dfbf5d0))
* **license-check:** consume the fleet-shared reusable workflow ([#1758](https://github.com/MustardSeedNetworks/seed/issues/1758)) ([2f2cdfe](https://github.com/MustardSeedNetworks/seed/commit/2f2cdfe7c18f8e6e4abc5647f783c0c2f6e9abc0))
* lint the Windows tree with GOOS=windows, gating new findings only ([#2415](https://github.com/MustardSeedNetworks/seed/issues/2415)) ([dbada11](https://github.com/MustardSeedNetworks/seed/commit/dbada11901927e8eb5f2d1653895398fa1076e99))
* **lint:** enforce full-tree Go lint ([#1828](https://github.com/MustardSeedNetworks/seed/issues/1828)) ([d969f5f](https://github.com/MustardSeedNetworks/seed/commit/d969f5fe6f3706f774c3afdfbf0582244dad5a92))
* make .nvmrc the only source for the Node version ([#2165](https://github.com/MustardSeedNetworks/seed/issues/2165)) ([7da1f45](https://github.com/MustardSeedNetworks/seed/commit/7da1f456117a258b9cb2bd3edc79ed08a1dc0aaa))
* make CI conformance a blocking gate ([#1924](https://github.com/MustardSeedNetworks/seed/issues/1924)) ([a725441](https://github.com/MustardSeedNetworks/seed/commit/a725441450bdf9abe248f62b3d851e8a06ceb218))
* make gate implementations trigger the gates they implement ([#2160](https://github.com/MustardSeedNetworks/seed/issues/2160)) ([ca29d0a](https://github.com/MustardSeedNetworks/seed/commit/ca29d0a1096c0b7847dca32f4d523ff8b29eb595))
* make release builds reproducible ([#2261](https://github.com/MustardSeedNetworks/seed/issues/2261)) ([f2e02b1](https://github.com/MustardSeedNetworks/seed/commit/f2e02b138c4569e26d7ff55d6c4643426832fff0))
* make required checks report on merge_group ([#1898](https://github.com/MustardSeedNetworks/seed/issues/1898)) ([28bba41](https://github.com/MustardSeedNetworks/seed/commit/28bba41e4e2d932f0eb76d33c968800494db8112))
* mock the Storybook provider bootstrap and gate on console noise ([#2257](https://github.com/MustardSeedNetworks/seed/issues/2257)) ([b528978](https://github.com/MustardSeedNetworks/seed/commit/b5289787d7a2341a67141b879a597b044e83ee27))
* never cancel a CI run on main ([#2264](https://github.com/MustardSeedNetworks/seed/issues/2264)) ([aeac902](https://github.com/MustardSeedNetworks/seed/commit/aeac902f0d935b8e519f2b946daaea4d0605a45d))
* **oui:** open the refresh PR with the msn-ci-bot App token ([#2364](https://github.com/MustardSeedNetworks/seed/issues/2364)) ([993975a](https://github.com/MustardSeedNetworks/seed/commit/993975a86da19d53f9d53402de4fe53b04c6225e)), closes [#2362](https://github.com/MustardSeedNetworks/seed/issues/2362)
* **perf:** build UI once, add job timeouts, least-privilege ([#1733](https://github.com/MustardSeedNetworks/seed/issues/1733)) ([02e2a17](https://github.com/MustardSeedNetworks/seed/commit/02e2a17bc8015357b8a61ad16e8242ca17c8526f))
* pin Node via the setup-node composite everywhere ([#1836](https://github.com/MustardSeedNetworks/seed/issues/1836)) ([8b6ad41](https://github.com/MustardSeedNetworks/seed/commit/8b6ad41aba5502a9fcf62846ad7b48463cb80c75))
* pin the remaining go install tool versions ([#1907](https://github.com/MustardSeedNetworks/seed/issues/1907)) ([24df592](https://github.com/MustardSeedNetworks/seed/commit/24df592b1cbb13fe8bfc7f97f8f6be114f655c3b))
* reconcile skipped releases with a 3-hourly release-please run ([#1959](https://github.com/MustardSeedNetworks/seed/issues/1959)) ([555a3e2](https://github.com/MustardSeedNetworks/seed/commit/555a3e2d2c1e2a6ab97332a0c8a15f30e05f5039))
* reconcile the changelog against the commits each tag contains ([#2220](https://github.com/MustardSeedNetworks/seed/issues/2220)) ([6b399f0](https://github.com/MustardSeedNetworks/seed/commit/6b399f09dc4bce729a96cfc720f0dee1ecd7ba85)), closes [#2213](https://github.com/MustardSeedNetworks/seed/issues/2213)
* refuse to release a tag whose commit never passed CI ([#2167](https://github.com/MustardSeedNetworks/seed/issues/2167)) ([5dd8be5](https://github.com/MustardSeedNetworks/seed/commit/5dd8be5ffc0e2cf9e904a71aef80d477b98047a7))
* refuse to start tests while orphaned test binaries are running ([#1997](https://github.com/MustardSeedNetworks/seed/issues/1997)) ([c39a7ae](https://github.com/MustardSeedNetworks/seed/commit/c39a7ae170c5ce01747b34568879803d46a5e076))
* **release:** use msn-ci-bot App token for release-please ([#1745](https://github.com/MustardSeedNetworks/seed/issues/1745)) ([515b298](https://github.com/MustardSeedNetworks/seed/commit/515b298f7c21e49b850f617576d15f805d38bc9f))
* **release:** verify primary artifact coverage ([#1800](https://github.com/MustardSeedNetworks/seed/issues/1800)) ([fd52fc6](https://github.com/MustardSeedNetworks/seed/commit/fd52fc6662938054ee8af13605982df783cb20a6))
* remove lint exclusions for files that no longer exist ([#1909](https://github.com/MustardSeedNetworks/seed/issues/1909)) ([c759fda](https://github.com/MustardSeedNetworks/seed/commit/c759fdaa6715db429060e1b4da360281ba1666f4))
* require a pushed tag for a real release ([#2229](https://github.com/MustardSeedNetworks/seed/issues/2229)) ([c4aa777](https://github.com/MustardSeedNetworks/seed/commit/c4aa777378df443ea3216c6cbd6161b5b9905aea)), closes [#2228](https://github.com/MustardSeedNetworks/seed/issues/2228)
* retry npm audit when the advisory endpoint is the thing that failed ([#2396](https://github.com/MustardSeedNetworks/seed/issues/2396)) ([50d1004](https://github.com/MustardSeedNetworks/seed/commit/50d10044972ebd25667f7db348000dbf9ed15e9b)), closes [#2387](https://github.com/MustardSeedNetworks/seed/issues/2387)
* retry the benchstat install and prove the retry fails closed ([#2273](https://github.com/MustardSeedNetworks/seed/issues/2273)) ([16484ab](https://github.com/MustardSeedNetworks/seed/commit/16484ab3d6ee484d1ec1d23315b1d63ba9a9743f)), closes [#2159](https://github.com/MustardSeedNetworks/seed/issues/2159)
* route-consumer and feature-catalog gates ([#2328](https://github.com/MustardSeedNetworks/seed/issues/2328)) ([341cb74](https://github.com/MustardSeedNetworks/seed/commit/341cb7479876220c83d7e00c3c932ab1968e7cf9))
* run the package-reachability gate on pull requests ([#2274](https://github.com/MustardSeedNetworks/seed/issues/2274)) ([0223f53](https://github.com/MustardSeedNetworks/seed/commit/0223f53f5013c1a06c6ab1993d831f81ba265b5a)), closes [#2138](https://github.com/MustardSeedNetworks/seed/issues/2138)
* scope workflow permissions to jobs and gate on zizmor ([#1833](https://github.com/MustardSeedNetworks/seed/issues/1833)) ([1d9abe3](https://github.com/MustardSeedNetworks/seed/commit/1d9abe343240bc5d3319e190f1ecdc6673b1dccb))
* **security:** add Semgrep SAST gate, pin curl|sh install ([#1737](https://github.com/MustardSeedNetworks/seed/issues/1737)) ([ecbc6ec](https://github.com/MustardSeedNetworks/seed/commit/ecbc6ec12d383d3e34fe9408f7d387d90308af9b)), closes [#1736](https://github.com/MustardSeedNetworks/seed/issues/1736)
* **semgrep:** consume the fleet-shared reusable Semgrep workflow ([#1760](https://github.com/MustardSeedNetworks/seed/issues/1760)) ([a88ef4d](https://github.com/MustardSeedNetworks/seed/commit/a88ef4d32e4e379ef0077f5781bd866850aa0c43))
* serialise Release Please so concurrent runs stop racing the ref ([#2025](https://github.com/MustardSeedNetworks/seed/issues/2025)) ([c909bed](https://github.com/MustardSeedNetworks/seed/commit/c909bed625f35ce0bf23a973916b3c456f631528))
* stop checkout persisting credentials into the workspace ([#2242](https://github.com/MustardSeedNetworks/seed/issues/2242)) ([9196341](https://github.com/MustardSeedNetworks/seed/commit/9196341f55f4a9d337b2a3212808f7e580cd20e2)), closes [#2241](https://github.com/MustardSeedNetworks/seed/issues/2241)
* stop PRs writing their own cache copies ([#1896](https://github.com/MustardSeedNetworks/seed/issues/1896)) ([021f6c1](https://github.com/MustardSeedNetworks/seed/commit/021f6c1c44bfee5b615c24a78a250b32f7b91dc4))
* stop the PR body lint cutting Testing Evidence at a fenced heading ([#2002](https://github.com/MustardSeedNetworks/seed/issues/2002)) ([b0518d3](https://github.com/MustardSeedNetworks/seed/commit/b0518d311b7e1ddebefcbc5f22dab2b2dd24af2f))
* use the App Client ID instead of the deprecated app-id input ([#2181](https://github.com/MustardSeedNetworks/seed/issues/2181)) ([4949c6f](https://github.com/MustardSeedNetworks/seed/commit/4949c6f9c971b29f82d0e6b958ca9b567d1a4d44))
* wire the shared dependency-review gate into CI ([#2368](https://github.com/MustardSeedNetworks/seed/issues/2368)) ([561b456](https://github.com/MustardSeedNetworks/seed/commit/561b456559d14ad776ecc5625ee26be098756d46)), closes [#2367](https://github.com/MustardSeedNetworks/seed/issues/2367)


### Miscellaneous

* **build:** remove Docker/GHCR publishing ([#1729](https://github.com/MustardSeedNetworks/seed/issues/1729)) ([513e1e0](https://github.com/MustardSeedNetworks/seed/commit/513e1e01d4291e13fa4e32231371644a26778e2e))
* **ci:** add filename-policy gate for decomposed packages ([#1617](https://github.com/MustardSeedNetworks/seed/issues/1617)) ([cd8642c](https://github.com/MustardSeedNetworks/seed/commit/cd8642ccea29b2324573d43447f2a2a2d8b8772b))
* **ci:** remove dependabot, Renovate covers the same ecosystems ([#1885](https://github.com/MustardSeedNetworks/seed/issues/1885)) ([9ab267e](https://github.com/MustardSeedNetworks/seed/commit/9ab267eee2a6e5671fe87aca96fda4c5517088f8))
* delete dead subsystems (config-migration, wake-on-LAN, iperf auto-installer) ([#1762](https://github.com/MustardSeedNetworks/seed/issues/1762)) ([d34e6ce](https://github.com/MustardSeedNetworks/seed/commit/d34e6cecbacb7bafb322d2a699d8a8b9224292b0))
* delete the update service ([#2354](https://github.com/MustardSeedNetworks/seed/issues/2354)) ([5bdfe4d](https://github.com/MustardSeedNetworks/seed/commit/5bdfe4d72dcc740adec04b3dd5f607cb6864cd22))
* **deps:** always-latest toolchain sweep (lockstep with stem) ([#1687](https://github.com/MustardSeedNetworks/seed/issues/1687)) ([60b54c4](https://github.com/MustardSeedNetworks/seed/commit/60b54c415ab2a120a5c39a98b0a2838859086868))
* **deps:** lock file maintenance ([#1861](https://github.com/MustardSeedNetworks/seed/issues/1861)) ([07a09e0](https://github.com/MustardSeedNetworks/seed/commit/07a09e03876250205d941d64f5fe2e644948630d))
* **deps:** lock file maintenance ([#1869](https://github.com/MustardSeedNetworks/seed/issues/1869)) ([4fc7e3e](https://github.com/MustardSeedNetworks/seed/commit/4fc7e3e14eb28edf2013da793e1cb900e9fbdc3c))
* **deps:** lock file maintenance ([#1919](https://github.com/MustardSeedNetworks/seed/issues/1919)) ([95e1b78](https://github.com/MustardSeedNetworks/seed/commit/95e1b780f428964b3d9d09d378a2232bd005cdce))
* **deps:** lock file maintenance ([#1963](https://github.com/MustardSeedNetworks/seed/issues/1963)) ([1ad5d08](https://github.com/MustardSeedNetworks/seed/commit/1ad5d0873c25f0b2515afbce6023bbec72c81ad2))
* **deps:** lock file maintenance ([#2019](https://github.com/MustardSeedNetworks/seed/issues/2019)) ([738ff0c](https://github.com/MustardSeedNetworks/seed/commit/738ff0ce1f85ee48e0aa2a371bf687e64c1ae6a3))
* **deps:** lock file maintenance ([#2020](https://github.com/MustardSeedNetworks/seed/issues/2020)) ([768df7e](https://github.com/MustardSeedNetworks/seed/commit/768df7ecb46ebee5270025b2063f8c1df092c0b4))
* **deps:** lock file maintenance ([#2022](https://github.com/MustardSeedNetworks/seed/issues/2022)) ([fad56f9](https://github.com/MustardSeedNetworks/seed/commit/fad56f93131434292f37eab8917dff6390942ad3))
* **deps:** lock file maintenance ([#2028](https://github.com/MustardSeedNetworks/seed/issues/2028)) ([53ea624](https://github.com/MustardSeedNetworks/seed/commit/53ea624cf362dd94208e40bc735a88ef71e09abc))
* **deps:** lock file maintenance ([#2030](https://github.com/MustardSeedNetworks/seed/issues/2030)) ([cefba60](https://github.com/MustardSeedNetworks/seed/commit/cefba605b8a56d34de99e28ef71886cc6ccc584f))
* **deps:** lock file maintenance ([#2040](https://github.com/MustardSeedNetworks/seed/issues/2040)) ([90714bb](https://github.com/MustardSeedNetworks/seed/commit/90714bbce76be286a86e09148590ad347393e161))
* **deps:** lock file maintenance ([#2044](https://github.com/MustardSeedNetworks/seed/issues/2044)) ([1af879a](https://github.com/MustardSeedNetworks/seed/commit/1af879aa8df9773c8d15fa05293e128a744725ee))
* **deps:** lock file maintenance ([#2048](https://github.com/MustardSeedNetworks/seed/issues/2048)) ([cd53f22](https://github.com/MustardSeedNetworks/seed/commit/cd53f226200d99a8fea781c46f83599315bf6108))
* **deps:** lock file maintenance ([#2054](https://github.com/MustardSeedNetworks/seed/issues/2054)) ([4f53ba3](https://github.com/MustardSeedNetworks/seed/commit/4f53ba3132756fa954ba0e9a2e1195cbd55363a6))
* **deps:** lock file maintenance ([#2068](https://github.com/MustardSeedNetworks/seed/issues/2068)) ([b3081b3](https://github.com/MustardSeedNetworks/seed/commit/b3081b3503734c637c6352bcee56b9b166d34569))
* **deps:** lock file maintenance ([#2090](https://github.com/MustardSeedNetworks/seed/issues/2090)) ([956dfb9](https://github.com/MustardSeedNetworks/seed/commit/956dfb98f11b72606ed66028bc5b5dba5e4d7f05))
* **deps:** lock file maintenance ([#2106](https://github.com/MustardSeedNetworks/seed/issues/2106)) ([4b6e15c](https://github.com/MustardSeedNetworks/seed/commit/4b6e15c48d53086bab8a37cef15c125ee7ebab92))
* **deps:** lock file maintenance ([#2108](https://github.com/MustardSeedNetworks/seed/issues/2108)) ([864ec71](https://github.com/MustardSeedNetworks/seed/commit/864ec719b0d02f0eda1de027856a4e34c19f97ec))
* **deps:** lock file maintenance ([#2121](https://github.com/MustardSeedNetworks/seed/issues/2121)) ([74c03cd](https://github.com/MustardSeedNetworks/seed/commit/74c03cd46323bbab96cf5799febc58b27b374997))
* **deps:** lock file maintenance ([#2145](https://github.com/MustardSeedNetworks/seed/issues/2145)) ([032c2a2](https://github.com/MustardSeedNetworks/seed/commit/032c2a205dfe758a126b970d8377cd8d64730b9d))
* **deps:** lock file maintenance ([#2158](https://github.com/MustardSeedNetworks/seed/issues/2158)) ([79294fd](https://github.com/MustardSeedNetworks/seed/commit/79294fd5daef15c73a41d532b198b80f1e27b02f))
* **deps:** lock file maintenance ([#2173](https://github.com/MustardSeedNetworks/seed/issues/2173)) ([27f9af8](https://github.com/MustardSeedNetworks/seed/commit/27f9af84ec7638a8a501ce41f2a1883b1d0abe34))
* **deps:** lock file maintenance ([#2182](https://github.com/MustardSeedNetworks/seed/issues/2182)) ([8691f55](https://github.com/MustardSeedNetworks/seed/commit/8691f5538e75e419236798af68a0831f6bb42c1e))
* **deps:** lock file maintenance ([#2183](https://github.com/MustardSeedNetworks/seed/issues/2183)) ([f4e7214](https://github.com/MustardSeedNetworks/seed/commit/f4e72148281db437c64453c8f3e30ede264c4fb6))
* **deps:** lock file maintenance ([#2188](https://github.com/MustardSeedNetworks/seed/issues/2188)) ([61fbc80](https://github.com/MustardSeedNetworks/seed/commit/61fbc800700e4e8c9afaa384e532617561629148))
* **deps:** lock file maintenance ([#2191](https://github.com/MustardSeedNetworks/seed/issues/2191)) ([4341e66](https://github.com/MustardSeedNetworks/seed/commit/4341e66f60e3b4ab040722a6aadbcade0e93c659))
* **deps:** lock file maintenance ([#2192](https://github.com/MustardSeedNetworks/seed/issues/2192)) ([de09116](https://github.com/MustardSeedNetworks/seed/commit/de09116cd9fd9f27d99375e936334b3eba6bf41f))
* **deps:** lock file maintenance ([#2221](https://github.com/MustardSeedNetworks/seed/issues/2221)) ([167aa9a](https://github.com/MustardSeedNetworks/seed/commit/167aa9ababbb04b763cc2b32556cf80ec58c0bef))
* **deps:** lock file maintenance ([#2223](https://github.com/MustardSeedNetworks/seed/issues/2223)) ([d8efacc](https://github.com/MustardSeedNetworks/seed/commit/d8efaccec5ac66020dbe57e38587eb1b6e1362a1))
* **deps:** lock file maintenance ([#2243](https://github.com/MustardSeedNetworks/seed/issues/2243)) ([aee9960](https://github.com/MustardSeedNetworks/seed/commit/aee99602044a36e022ca85dbb3435ddda2335779))
* **deps:** lock file maintenance ([#2281](https://github.com/MustardSeedNetworks/seed/issues/2281)) ([d579cb7](https://github.com/MustardSeedNetworks/seed/commit/d579cb7f09a046f97cfc60ce5238a754c9a74a71))
* **deps:** lock file maintenance ([#2332](https://github.com/MustardSeedNetworks/seed/issues/2332)) ([cdc1443](https://github.com/MustardSeedNetworks/seed/commit/cdc144351aee6d7d58c9ab636c3524fc45baf354))
* **deps:** lock file maintenance ([#2333](https://github.com/MustardSeedNetworks/seed/issues/2333)) ([fdafa33](https://github.com/MustardSeedNetworks/seed/commit/fdafa332f6fbc5fe227617e72ec6e9c66dee7a1b))
* **deps:** lock file maintenance ([#2340](https://github.com/MustardSeedNetworks/seed/issues/2340)) ([ec1c55d](https://github.com/MustardSeedNetworks/seed/commit/ec1c55d2d0f3715e12b20a2be25f972b9ccf7e78))
* **deps:** lock file maintenance ([#2344](https://github.com/MustardSeedNetworks/seed/issues/2344)) ([c7b47a4](https://github.com/MustardSeedNetworks/seed/commit/c7b47a403a6fe926ccb9463275c7893224e924cb))
* **deps:** lock file maintenance ([#2355](https://github.com/MustardSeedNetworks/seed/issues/2355)) ([0f83dfa](https://github.com/MustardSeedNetworks/seed/commit/0f83dfa500b321689411f618a9e9d9d0ddf6ce85))
* **deps:** lock file maintenance ([#2373](https://github.com/MustardSeedNetworks/seed/issues/2373)) ([8afd30c](https://github.com/MustardSeedNetworks/seed/commit/8afd30c1a0b5186e933f2b845d00df8871cdeefa))
* **deps:** lock file maintenance ([#2400](https://github.com/MustardSeedNetworks/seed/issues/2400)) ([87ca6ad](https://github.com/MustardSeedNetworks/seed/commit/87ca6adaac0df7fd95c54db3ee348c674c1643bd))
* **deps:** lock file maintenance ([#2404](https://github.com/MustardSeedNetworks/seed/issues/2404)) ([b973dcc](https://github.com/MustardSeedNetworks/seed/commit/b973dccf39425fc3dfa6f94df584b6232704ece1))
* **deps:** lock file maintenance ([#2411](https://github.com/MustardSeedNetworks/seed/issues/2411)) ([39a6ce5](https://github.com/MustardSeedNetworks/seed/commit/39a6ce5e3901663cb8ccb956b13c1aa399b98869))
* **deps:** lock file maintenance ([#2419](https://github.com/MustardSeedNetworks/seed/issues/2419)) ([266a8c0](https://github.com/MustardSeedNetworks/seed/commit/266a8c0d12b4297ee5c921b1e8832885c81cadeb))
* **deps:** lock file maintenance ([#2427](https://github.com/MustardSeedNetworks/seed/issues/2427)) ([53c1c1a](https://github.com/MustardSeedNetworks/seed/commit/53c1c1a053878edb7f3d06cec6c9dd28755d35b8))
* **deps:** move to Go 1.27.0 ([#2041](https://github.com/MustardSeedNetworks/seed/issues/2041)) ([175005d](https://github.com/MustardSeedNetworks/seed/commit/175005d20455fc288085d52df3f7fa4f30874129))
* **deps:** refresh Go and Node dependencies to latest ([#2335](https://github.com/MustardSeedNetworks/seed/issues/2335)) ([6da45a4](https://github.com/MustardSeedNetworks/seed/commit/6da45a46c822d4f41ebadc4287781374d1961974)), closes [#2334](https://github.com/MustardSeedNetworks/seed/issues/2334)
* **deps:** refresh go module graph ([#1690](https://github.com/MustardSeedNetworks/seed/issues/1690)) ([82144b5](https://github.com/MustardSeedNetworks/seed/commit/82144b5e5c5c479289df6b759aaedb3119509b06))
* **deps:** sweep the frontend dependencies in one change ([#2005](https://github.com/MustardSeedNetworks/seed/issues/2005)) ([191b5bb](https://github.com/MustardSeedNetworks/seed/commit/191b5bb0521c4b1fa8ac343e09f70b519efa165c))
* **deps:** take codeql-action to v4.37.7 ([#1873](https://github.com/MustardSeedNetworks/seed/issues/1873)) ([178f9e5](https://github.com/MustardSeedNetworks/seed/commit/178f9e557787618370c6e0d4c1a6b88be29c06f0))
* **deps:** take remaining dependencies to latest ([#1864](https://github.com/MustardSeedNetworks/seed/issues/1864)) ([4a99249](https://github.com/MustardSeedNetworks/seed/commit/4a99249e84f5b0c08607369012c5fb7feb73f007))
* **deps:** take the frontend toolchain to latest and adopt TypeScript 7 ([#1852](https://github.com/MustardSeedNetworks/seed/issues/1852)) ([2928ca2](https://github.com/MustardSeedNetworks/seed/commit/2928ca2326eef0edfd9747b2884c14ff1edcef26))
* **deps:** update actions/checkout action to v5.1.0 ([#2253](https://github.com/MustardSeedNetworks/seed/issues/2253)) ([e7d38db](https://github.com/MustardSeedNetworks/seed/commit/e7d38db5ae445c15174ced115f429029566dd999))
* **deps:** update actions/checkout action to v7 ([#2227](https://github.com/MustardSeedNetworks/seed/issues/2227)) ([a13080e](https://github.com/MustardSeedNetworks/seed/commit/a13080edd197671e269c61788954b10753aef4c7))
* **deps:** update actions/upload-artifact action to v7 ([#2131](https://github.com/MustardSeedNetworks/seed/issues/2131)) ([d011bef](https://github.com/MustardSeedNetworks/seed/commit/d011befa6778ae2cf40f524c13460e2d5c17ed46))
* **deps:** update commitlint monorepo ([#1846](https://github.com/MustardSeedNetworks/seed/issues/1846)) ([2620f7a](https://github.com/MustardSeedNetworks/seed/commit/2620f7a6a56625a9e266515f533ed0f6b3fe181e))
* **deps:** update dependency @babel/core to v8 ([#1994](https://github.com/MustardSeedNetworks/seed/issues/1994)) ([38f5fe8](https://github.com/MustardSeedNetworks/seed/commit/38f5fe8bb40b01a05b34758fd29f97a319266b17))
* **deps:** update dependency @biomejs/biome to v2.5.10 ([#2013](https://github.com/MustardSeedNetworks/seed/issues/2013)) ([1c02bba](https://github.com/MustardSeedNetworks/seed/commit/1c02bbad925593890fd12cfa56cd71ef5b27e15c))
* **deps:** update dependency @biomejs/biome to v2.5.10 ([#2064](https://github.com/MustardSeedNetworks/seed/issues/2064)) ([7e87dd1](https://github.com/MustardSeedNetworks/seed/commit/7e87dd1c94b492c336babcf800f3c71fc91b3b3b))
* **deps:** update dependency @biomejs/biome to v2.5.11 ([#2251](https://github.com/MustardSeedNetworks/seed/issues/2251)) ([4580213](https://github.com/MustardSeedNetworks/seed/commit/45802137c68b084919cf66f95578e517923e58bb))
* **deps:** update dependency @biomejs/biome to v2.5.11 ([#2252](https://github.com/MustardSeedNetworks/seed/issues/2252)) ([4165c9f](https://github.com/MustardSeedNetworks/seed/commit/4165c9f83549b619548261fe9fa313ccca3912a8))
* **deps:** update dependency @biomejs/biome to v2.5.11 ([#2338](https://github.com/MustardSeedNetworks/seed/issues/2338)) ([fcdb294](https://github.com/MustardSeedNetworks/seed/commit/fcdb2940bbd8610f663070b604cac8163d4eab00))
* **deps:** update dependency @biomejs/biome to v2.5.11 ([#2358](https://github.com/MustardSeedNetworks/seed/issues/2358)) ([38dfc3f](https://github.com/MustardSeedNetworks/seed/commit/38dfc3f283225e486c7b0bbb161ec6e64dfe1224))
* **deps:** update dependency @biomejs/biome to v2.5.9 ([#2009](https://github.com/MustardSeedNetworks/seed/issues/2009)) ([9424489](https://github.com/MustardSeedNetworks/seed/commit/9424489b231951749913444b8115fb58cda6da16))
* **deps:** update dependency @testing-library/react to v16.3.3 ([#2244](https://github.com/MustardSeedNetworks/seed/issues/2244)) ([ee7e8b8](https://github.com/MustardSeedNetworks/seed/commit/ee7e8b8e8383bc463446cba9cab4cc3aac2b7c0c))
* **deps:** update dependency @testing-library/react to v16.3.3 ([#2349](https://github.com/MustardSeedNetworks/seed/issues/2349)) ([a39f6ff](https://github.com/MustardSeedNetworks/seed/commit/a39f6ff3f577b14ac7d316d42aca73506f918c53))
* **deps:** update dependency @types/node to v26.3.0 ([#2172](https://github.com/MustardSeedNetworks/seed/issues/2172)) ([be93d4b](https://github.com/MustardSeedNetworks/seed/commit/be93d4baffcd4e5d30e6e33aa6b01235076cdfa3))
* **deps:** update dependency @types/node to v26.4.0 ([#2226](https://github.com/MustardSeedNetworks/seed/issues/2226)) ([8cc2d8b](https://github.com/MustardSeedNetworks/seed/commit/8cc2d8b7a0adebee1eed9cfb8685d4f0059629b7))
* **deps:** update dependency @types/react-dom to v19.2.5 ([#2140](https://github.com/MustardSeedNetworks/seed/issues/2140)) ([d670aa1](https://github.com/MustardSeedNetworks/seed/commit/d670aa108e0d89e154038ee39d03f052a2b059a2))
* **deps:** update dependency @vitejs/plugin-react to v6.1.0 ([#1838](https://github.com/MustardSeedNetworks/seed/issues/1838)) ([6ab2e29](https://github.com/MustardSeedNetworks/seed/commit/6ab2e29db7c36fee34126605a31cbebdd4fc56e9))
* **deps:** update dependency @vitejs/plugin-react to v6.1.0 ([#2034](https://github.com/MustardSeedNetworks/seed/issues/2034)) ([a321e5e](https://github.com/MustardSeedNetworks/seed/commit/a321e5e6c0a5e6bde21ca0f525e657049d536b90))
* **deps:** update dependency @vitejs/plugin-react to v6.1.1 ([#2384](https://github.com/MustardSeedNetworks/seed/issues/2384)) ([c069866](https://github.com/MustardSeedNetworks/seed/commit/c06986688cd69b542e3d5b51af679ebf28be7eb7))
* **deps:** update dependency fast-uri to v4.1.3 ([#2109](https://github.com/MustardSeedNetworks/seed/issues/2109)) ([63685a1](https://github.com/MustardSeedNetworks/seed/commit/63685a1c8814a802ef85dc7ced9b09dc1db15a61))
* **deps:** update dependency js-yaml to v5.4.0 ([#2190](https://github.com/MustardSeedNetworks/seed/issues/2190)) ([efa7e8f](https://github.com/MustardSeedNetworks/seed/commit/efa7e8f5dc9ed5a53fb8488fac9a6f0630d947d6))
* **deps:** update dependency js-yaml to v5.4.1 ([#2224](https://github.com/MustardSeedNetworks/seed/issues/2224)) ([2bc73d5](https://github.com/MustardSeedNetworks/seed/commit/2bc73d532d42ed506bcb6260dec5bd3384b706a8))
* **deps:** update dependency lint-staged to v17.3.0 ([#1853](https://github.com/MustardSeedNetworks/seed/issues/1853)) ([55a9083](https://github.com/MustardSeedNetworks/seed/commit/55a90837a2d33d40cf1d3899657d8133aad7bf82))
* **deps:** update dependency lint-staged to v17.4.1 ([#2233](https://github.com/MustardSeedNetworks/seed/issues/2233)) ([1158935](https://github.com/MustardSeedNetworks/seed/commit/115893566a1a2578c76f020b11dff25b5e3fe625))
* **deps:** update dependency lint-staged to v17.4.1 ([#2339](https://github.com/MustardSeedNetworks/seed/issues/2339)) ([568cd4a](https://github.com/MustardSeedNetworks/seed/commit/568cd4a148e14e3dcfe5fe056e1d95756a6864bd))
* **deps:** update dependency vite to v8.2.2 ([#2033](https://github.com/MustardSeedNetworks/seed/issues/2033)) ([631af76](https://github.com/MustardSeedNetworks/seed/commit/631af7610ca85d3fd48804c6bd486f7a5fa3daf6))
* **deps:** update frontend deps to latest + clear esbuild advisory ([#1666](https://github.com/MustardSeedNetworks/seed/issues/1666)) ([9d669bf](https://github.com/MustardSeedNetworks/seed/commit/9d669bfbc22b448c26986835c8f4e05f29ea2408))
* **deps:** update frontend toolchain ([#2014](https://github.com/MustardSeedNetworks/seed/issues/2014)) ([ed89fbe](https://github.com/MustardSeedNetworks/seed/commit/ed89fbeeac87a5caeabf7315d7157c6185f984c6))
* **deps:** update github actions ([#1974](https://github.com/MustardSeedNetworks/seed/issues/1974)) ([0fcb7ba](https://github.com/MustardSeedNetworks/seed/commit/0fcb7ba1ea204fd922c32d38afa70fe48b963f37))
* **deps:** update github actions ([#2180](https://github.com/MustardSeedNetworks/seed/issues/2180)) ([7c8c954](https://github.com/MustardSeedNetworks/seed/commit/7c8c95463e0f3d832a8a9ae6caa1ecb96891d766))
* **deps:** update Go modules to latest ([#1667](https://github.com/MustardSeedNetworks/seed/issues/1667)) ([2153916](https://github.com/MustardSeedNetworks/seed/commit/21539163bc5ea64f432991a9b2c2b0d3b96f3477))
* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.12.2 ([#1886](https://github.com/MustardSeedNetworks/seed/issues/1886)) ([f064427](https://github.com/MustardSeedNetworks/seed/commit/f064427e15ef621e5936cc9a104c173f55ccf94e))
* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.13.0 ([#1975](https://github.com/MustardSeedNetworks/seed/issues/1975)) ([659d9c7](https://github.com/MustardSeedNetworks/seed/commit/659d9c71e26ab3735e739bcaf78d3c74a12b633f))
* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.13.1 ([#1989](https://github.com/MustardSeedNetworks/seed/issues/1989)) ([82080d1](https://github.com/MustardSeedNetworks/seed/commit/82080d1cb997e585cf40e42dfab74ca72441e2f1))
* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.13.2 ([#2177](https://github.com/MustardSeedNetworks/seed/issues/2177)) ([144eac5](https://github.com/MustardSeedNetworks/seed/commit/144eac5a0f6ab83291247cc76114f55ab65a1b5e))
* **deps:** update module github.com/google/go-licenses to v2 ([#1910](https://github.com/MustardSeedNetworks/seed/issues/1910)) ([4968dc5](https://github.com/MustardSeedNetworks/seed/commit/4968dc5eb9683a86d2a2144600eb0f462d01b4c6))
* **deps:** update module honnef.co/go/tools to v0.8.0 ([#1990](https://github.com/MustardSeedNetworks/seed/issues/1990)) ([ffea7e7](https://github.com/MustardSeedNetworks/seed/commit/ffea7e7e4091d9234d2df45155a11bbad14153bb))
* **deps:** update module honnef.co/go/tools to v0.8.1 ([#2004](https://github.com/MustardSeedNetworks/seed/issues/2004)) ([74ae649](https://github.com/MustardSeedNetworks/seed/commit/74ae64946351544c903ec509a1be23d0121ce4f6))
* **deps:** update node.js to v26.8.0 ([#2124](https://github.com/MustardSeedNetworks/seed/issues/2124)) ([6b5abbb](https://github.com/MustardSeedNetworks/seed/commit/6b5abbbc6fb270c7bf862b38c8e160c3bc759312))
* **deps:** update node.js to v26.8.1 ([#2141](https://github.com/MustardSeedNetworks/seed/issues/2141)) ([b8e6d16](https://github.com/MustardSeedNetworks/seed/commit/b8e6d168705c6a2683737a62558a641644cd2316))
* **deps:** update storybook monorepo to v10.5.10 ([#2015](https://github.com/MustardSeedNetworks/seed/issues/2015)) ([fcff300](https://github.com/MustardSeedNetworks/seed/commit/fcff300aa7ff8355a9db3e60821f9a89770818cf))
* **deps:** update storybook monorepo to v10.5.10 ([#2037](https://github.com/MustardSeedNetworks/seed/issues/2037)) ([d924bc5](https://github.com/MustardSeedNetworks/seed/commit/d924bc5c3bfc13ee8cdb8115427ee5d649e1bcf8))
* **deps:** update storybook monorepo to v10.5.9 ([#1855](https://github.com/MustardSeedNetworks/seed/issues/1855)) ([7e0a1b5](https://github.com/MustardSeedNetworks/seed/commit/7e0a1b5d291495969762f91fed9349302ba7a8e2))
* **dhcp:** drop the Windows DHCP helpers nothing calls ([#2290](https://github.com/MustardSeedNetworks/seed/issues/2290)) ([6b6b690](https://github.com/MustardSeedNetworks/seed/commit/6b6b69097f16cd4fae7d1567a616332283ab7395)), closes [#2275](https://github.com/MustardSeedNetworks/seed/issues/2275)
* **dhcp:** remove the phantom Ack timing field ([#2095](https://github.com/MustardSeedNetworks/seed/issues/2095)) ([25b3f73](https://github.com/MustardSeedNetworks/seed/commit/25b3f735048d5446173e7343ab52d4f71c35032e)), closes [#2052](https://github.com/MustardSeedNetworks/seed/issues/2052)
* **discovery:** refresh embedded IEEE OUI registry (20260814) ([#1829](https://github.com/MustardSeedNetworks/seed/issues/1829)) ([6fe719a](https://github.com/MustardSeedNetworks/seed/commit/6fe719a7a27962b98e4c5b80034959b1a6376fbb))
* **discovery:** refresh embedded IEEE OUI registry (20260904) ([#2403](https://github.com/MustardSeedNetworks/seed/issues/2403)) ([fa9f438](https://github.com/MustardSeedNetworks/seed/commit/fa9f43805daf04d6a739ec873586f35f7ed28b74))
* **github:** standardize repo governance ([#1689](https://github.com/MustardSeedNetworks/seed/issues/1689)) ([f409599](https://github.com/MustardSeedNetworks/seed/commit/f40959915e63522e426b5c60236794122085977e))
* **i18n:** adopt the shared gate from MustardSeedNetworks/.github ([#2088](https://github.com/MustardSeedNetworks/seed/issues/2088)) ([e7b1627](https://github.com/MustardSeedNetworks/seed/commit/e7b16279fba027dcc02bb08e4b55cdc9f5645fe0)), closes [#2073](https://github.com/MustardSeedNetworks/seed/issues/2073)
* **license:** add license-key-circumvention clause to BUSL Additional Use Grant ([#1735](https://github.com/MustardSeedNetworks/seed/issues/1735)) ([e961114](https://github.com/MustardSeedNetworks/seed/commit/e96111461834308534e4712e5a5b4dd1586e9d23))
* **main:** release 0.211.0 ([#1698](https://github.com/MustardSeedNetworks/seed/issues/1698)) ([db007d9](https://github.com/MustardSeedNetworks/seed/commit/db007d91703bdb4ca3d92eb9ee5d64bda72154cd))
* **main:** release 0.212.0 ([#1610](https://github.com/MustardSeedNetworks/seed/issues/1610)) ([8124e7a](https://github.com/MustardSeedNetworks/seed/commit/8124e7a537eb0acb7c2ccddd18bd44a19efba990))
* **main:** release 0.212.0 ([#1749](https://github.com/MustardSeedNetworks/seed/issues/1749)) ([cb85fb5](https://github.com/MustardSeedNetworks/seed/commit/cb85fb5305eebc8da4824c8ceae8b5babce3d645))
* **main:** release 0.212.1 ([#1674](https://github.com/MustardSeedNetworks/seed/issues/1674)) ([33e4388](https://github.com/MustardSeedNetworks/seed/commit/33e4388b4faa927b72e176803f0271576c9fd848))
* **main:** release 0.212.1 ([#1785](https://github.com/MustardSeedNetworks/seed/issues/1785)) ([1986492](https://github.com/MustardSeedNetworks/seed/commit/1986492f17732efeedc1ca2e3f147f422a2dbfb5))
* **main:** release 0.212.10 ([#1902](https://github.com/MustardSeedNetworks/seed/issues/1902)) ([fcb302a](https://github.com/MustardSeedNetworks/seed/commit/fcb302a9353e92b8721c74a516e17a58dc7fa7ad))
* **main:** release 0.212.11 ([#1914](https://github.com/MustardSeedNetworks/seed/issues/1914)) ([ef64607](https://github.com/MustardSeedNetworks/seed/commit/ef64607710f0feee6156543f2a43038413431624))
* **main:** release 0.212.2 ([#1826](https://github.com/MustardSeedNetworks/seed/issues/1826)) ([4f39179](https://github.com/MustardSeedNetworks/seed/commit/4f39179c5bdf47c58349fffbd2e5057fa13a91d1))
* **main:** release 0.212.3 ([#1830](https://github.com/MustardSeedNetworks/seed/issues/1830)) ([6710f5f](https://github.com/MustardSeedNetworks/seed/commit/6710f5f9dc2012d9c2cbde61a2f61174f3efe1e6))
* **main:** release 0.212.4 ([#1871](https://github.com/MustardSeedNetworks/seed/issues/1871)) ([3ad7022](https://github.com/MustardSeedNetworks/seed/commit/3ad702254525f2a2f7efeab8e3ed53301a1ba432))
* **main:** release 0.212.5 ([#1874](https://github.com/MustardSeedNetworks/seed/issues/1874)) ([e62e0e2](https://github.com/MustardSeedNetworks/seed/commit/e62e0e2d27357df8243de97e45235b945a7a90f8))
* **main:** release 0.212.6 ([#1879](https://github.com/MustardSeedNetworks/seed/issues/1879)) ([2524418](https://github.com/MustardSeedNetworks/seed/commit/25244180c761de65c02955d16e4232e89d1272a1))
* **main:** release 0.212.7 ([#1889](https://github.com/MustardSeedNetworks/seed/issues/1889)) ([ddd0787](https://github.com/MustardSeedNetworks/seed/commit/ddd07877d7172e312712dcd690364736fd11f863))
* **main:** release 0.212.8 ([#1894](https://github.com/MustardSeedNetworks/seed/issues/1894)) ([81c023a](https://github.com/MustardSeedNetworks/seed/commit/81c023a803096d016dc25d327ff1a1048b24a33d))
* **main:** release 0.212.9 ([#1899](https://github.com/MustardSeedNetworks/seed/issues/1899)) ([4169bb8](https://github.com/MustardSeedNetworks/seed/commit/4169bb83b437beac0cfad07cb1789b1a4f8f6889))
* **main:** release 0.213.0 ([#1920](https://github.com/MustardSeedNetworks/seed/issues/1920)) ([6b5ff10](https://github.com/MustardSeedNetworks/seed/commit/6b5ff105362e77443f101c3eefb8cbfa9c35ef01))
* **main:** release 0.213.1 ([#1949](https://github.com/MustardSeedNetworks/seed/issues/1949)) ([94c580a](https://github.com/MustardSeedNetworks/seed/commit/94c580af5747dd596670f99b0426f39068b42fe6))
* **main:** release 0.213.10 ([#2012](https://github.com/MustardSeedNetworks/seed/issues/2012)) ([74597ca](https://github.com/MustardSeedNetworks/seed/commit/74597cae0eea3ddfff18407837a0153328000691))
* **main:** release 0.213.11 ([#2021](https://github.com/MustardSeedNetworks/seed/issues/2021)) ([d9b1412](https://github.com/MustardSeedNetworks/seed/commit/d9b1412263ca6b7acf6930f39c60f4f9bedff128))
* **main:** release 0.213.12 ([#2023](https://github.com/MustardSeedNetworks/seed/issues/2023)) ([b5bcb6c](https://github.com/MustardSeedNetworks/seed/commit/b5bcb6c6548298f436b507b4090d978393273228))
* **main:** release 0.213.13 ([#2026](https://github.com/MustardSeedNetworks/seed/issues/2026)) ([8ee7b50](https://github.com/MustardSeedNetworks/seed/commit/8ee7b50e896a695bdf5e8c79b7652d81b6f4cbf3))
* **main:** release 0.213.14 ([#2029](https://github.com/MustardSeedNetworks/seed/issues/2029)) ([ee60e6d](https://github.com/MustardSeedNetworks/seed/commit/ee60e6d2927670d24eb180ed871598e8b3756886))
* **main:** release 0.213.15 ([#2032](https://github.com/MustardSeedNetworks/seed/issues/2032)) ([9d11633](https://github.com/MustardSeedNetworks/seed/commit/9d116332234949b0fdbb2a83f50c2a8011c2b74c))
* **main:** release 0.213.16 ([#2035](https://github.com/MustardSeedNetworks/seed/issues/2035)) ([ddba951](https://github.com/MustardSeedNetworks/seed/commit/ddba95124853e8e54be31eefa59c72787c5eea4b))
* **main:** release 0.213.17 ([#2039](https://github.com/MustardSeedNetworks/seed/issues/2039)) ([7b2a402](https://github.com/MustardSeedNetworks/seed/commit/7b2a402465a18eeab3d16b762e2181b062faaa39))
* **main:** release 0.213.18 ([#2042](https://github.com/MustardSeedNetworks/seed/issues/2042)) ([d450290](https://github.com/MustardSeedNetworks/seed/commit/d4502901ac88825e5a94689b893d0b908616343f))
* **main:** release 0.213.19 ([#2045](https://github.com/MustardSeedNetworks/seed/issues/2045)) ([ed94ac5](https://github.com/MustardSeedNetworks/seed/commit/ed94ac565b913eff6c3e3bf404357bb249499934))
* **main:** release 0.213.2 ([#1955](https://github.com/MustardSeedNetworks/seed/issues/1955)) ([c7c157d](https://github.com/MustardSeedNetworks/seed/commit/c7c157d6a8acf468aa475c8cdcf707d609de0dff))
* **main:** release 0.213.20 ([#2047](https://github.com/MustardSeedNetworks/seed/issues/2047)) ([1bccdf9](https://github.com/MustardSeedNetworks/seed/commit/1bccdf923a3fad4a3a9292ea077c184b097fe3f8))
* **main:** release 0.213.21 ([#2049](https://github.com/MustardSeedNetworks/seed/issues/2049)) ([bf61076](https://github.com/MustardSeedNetworks/seed/commit/bf6107670887ab69ff15caae880e6571db47cd3c))
* **main:** release 0.213.22 ([#2055](https://github.com/MustardSeedNetworks/seed/issues/2055)) ([81017cf](https://github.com/MustardSeedNetworks/seed/commit/81017cf6c0faf8fa7d46235f1c5ef7e50b3e6aab))
* **main:** release 0.213.23 ([#2059](https://github.com/MustardSeedNetworks/seed/issues/2059)) ([1049019](https://github.com/MustardSeedNetworks/seed/commit/1049019e11f34fc46e5b9fa8c8aeba6d6d292729))
* **main:** release 0.213.24 ([#2065](https://github.com/MustardSeedNetworks/seed/issues/2065)) ([7d31a37](https://github.com/MustardSeedNetworks/seed/commit/7d31a37f1865f2f5b7a837332a779045f8265dc2))
* **main:** release 0.213.25 ([#2075](https://github.com/MustardSeedNetworks/seed/issues/2075)) ([fd491ee](https://github.com/MustardSeedNetworks/seed/commit/fd491ee0e31c3709d3029f16c0db3f27659cfcd4))
* **main:** release 0.213.26 ([#2080](https://github.com/MustardSeedNetworks/seed/issues/2080)) ([7d67ba2](https://github.com/MustardSeedNetworks/seed/commit/7d67ba2cff11fe65fb3a2937287494672855f077))
* **main:** release 0.213.27 ([#2082](https://github.com/MustardSeedNetworks/seed/issues/2082)) ([af514d0](https://github.com/MustardSeedNetworks/seed/commit/af514d03914be15ad3fc725ad84f03260961181e))
* **main:** release 0.213.28 ([#2087](https://github.com/MustardSeedNetworks/seed/issues/2087)) ([f39b3e4](https://github.com/MustardSeedNetworks/seed/commit/f39b3e421d309109474078f70071e2fd114537d7))
* **main:** release 0.213.29 ([#2110](https://github.com/MustardSeedNetworks/seed/issues/2110)) ([8456b7f](https://github.com/MustardSeedNetworks/seed/commit/8456b7fc92c6dbf163773a5be01ab25978fdf0c1))
* **main:** release 0.213.3 ([#1964](https://github.com/MustardSeedNetworks/seed/issues/1964)) ([849e45f](https://github.com/MustardSeedNetworks/seed/commit/849e45f57fe07b65e9c6764fd77026b28476dcae))
* **main:** release 0.213.30 ([#2112](https://github.com/MustardSeedNetworks/seed/issues/2112)) ([2dd20e3](https://github.com/MustardSeedNetworks/seed/commit/2dd20e3edb2fc728e42c547d348f84fc401d379b))
* **main:** release 0.213.31 ([#2115](https://github.com/MustardSeedNetworks/seed/issues/2115)) ([e7b69a2](https://github.com/MustardSeedNetworks/seed/commit/e7b69a2c37fe904887779299f9b59945adbe3a91))
* **main:** release 0.213.32 ([#2150](https://github.com/MustardSeedNetworks/seed/issues/2150)) ([edd207f](https://github.com/MustardSeedNetworks/seed/commit/edd207f514a6b3e1f9e9c6e2f7944cdb52cc0788))
* **main:** release 0.213.33 ([#2170](https://github.com/MustardSeedNetworks/seed/issues/2170)) ([5bbb502](https://github.com/MustardSeedNetworks/seed/commit/5bbb502a63aa0ec7bf3f42456bda502454c2b4fd))
* **main:** release 0.213.34 ([#2179](https://github.com/MustardSeedNetworks/seed/issues/2179)) ([7d487f6](https://github.com/MustardSeedNetworks/seed/commit/7d487f6976a6cbeb07618a44c77f3eaa494bb7bf))
* **main:** release 0.213.35 ([#2189](https://github.com/MustardSeedNetworks/seed/issues/2189)) ([1834413](https://github.com/MustardSeedNetworks/seed/commit/1834413b31bc6e876616a72acfa7284753852733))
* **main:** release 0.213.36 ([#2199](https://github.com/MustardSeedNetworks/seed/issues/2199)) ([da94be8](https://github.com/MustardSeedNetworks/seed/commit/da94be878f2182ba3a4d3968971b9612e09c2a08))
* **main:** release 0.213.37 ([#2205](https://github.com/MustardSeedNetworks/seed/issues/2205)) ([d77dc9d](https://github.com/MustardSeedNetworks/seed/commit/d77dc9d170f9ef232afb29b645cea4ce0310941c))
* **main:** release 0.213.38 ([#2209](https://github.com/MustardSeedNetworks/seed/issues/2209)) ([ee00328](https://github.com/MustardSeedNetworks/seed/commit/ee00328ab2a854f02f6ebea33d3a19e231beeb0b))
* **main:** release 0.213.39 ([#2212](https://github.com/MustardSeedNetworks/seed/issues/2212)) ([eaa59a4](https://github.com/MustardSeedNetworks/seed/commit/eaa59a476cbc22eb75b97fcefad1828d507380fd))
* **main:** release 0.213.4 ([#1979](https://github.com/MustardSeedNetworks/seed/issues/1979)) ([765fd7a](https://github.com/MustardSeedNetworks/seed/commit/765fd7acf517427bd39741ffa0de1140735b1b7f))
* **main:** release 0.213.40 ([#2217](https://github.com/MustardSeedNetworks/seed/issues/2217)) ([659ece0](https://github.com/MustardSeedNetworks/seed/commit/659ece0566a7c90914b467ed8114a5b9cdabe059))
* **main:** release 0.213.41 ([#2222](https://github.com/MustardSeedNetworks/seed/issues/2222)) ([c5001ea](https://github.com/MustardSeedNetworks/seed/commit/c5001ea9e165eeb718207f0985454f8f2ccda63d))
* **main:** release 0.213.42 ([#2265](https://github.com/MustardSeedNetworks/seed/issues/2265)) ([a193b96](https://github.com/MustardSeedNetworks/seed/commit/a193b96f5e550838b2bb5763164ea817975609f6))
* **main:** release 0.213.43 ([#2287](https://github.com/MustardSeedNetworks/seed/issues/2287)) ([1f55e25](https://github.com/MustardSeedNetworks/seed/commit/1f55e25cd7831cd761066c660717bbed9e76452f))
* **main:** release 0.213.44 ([#2307](https://github.com/MustardSeedNetworks/seed/issues/2307)) ([174a3dd](https://github.com/MustardSeedNetworks/seed/commit/174a3dd75f2e9bb64b94a4d8d6f0274a5f49e665))
* **main:** release 0.213.45 ([#2311](https://github.com/MustardSeedNetworks/seed/issues/2311)) ([589d521](https://github.com/MustardSeedNetworks/seed/commit/589d521259c91b78f4fd48b4c092bfe2c933791b))
* **main:** release 0.213.46 ([#2314](https://github.com/MustardSeedNetworks/seed/issues/2314)) ([ed77b66](https://github.com/MustardSeedNetworks/seed/commit/ed77b666c51ce837e8aa59a83785ba07a48410be))
* **main:** release 0.213.47 ([#2318](https://github.com/MustardSeedNetworks/seed/issues/2318)) ([5109435](https://github.com/MustardSeedNetworks/seed/commit/5109435a9ffc260cbf4168ece1b016d4ff1142fe))
* **main:** release 0.213.48 ([#2322](https://github.com/MustardSeedNetworks/seed/issues/2322)) ([5b2f866](https://github.com/MustardSeedNetworks/seed/commit/5b2f866c2ad6020bc641d02a03369a276e22ab77))
* **main:** release 0.213.49 ([#2346](https://github.com/MustardSeedNetworks/seed/issues/2346)) ([c898d32](https://github.com/MustardSeedNetworks/seed/commit/c898d32d6371727720acf648f7b513ae6ecc8e20))
* **main:** release 0.213.5 ([#1991](https://github.com/MustardSeedNetworks/seed/issues/1991)) ([e2af694](https://github.com/MustardSeedNetworks/seed/commit/e2af6945ab73b9356eb69ad45ee84629d63a86d4))
* **main:** release 0.213.50 ([#2352](https://github.com/MustardSeedNetworks/seed/issues/2352)) ([8eafc62](https://github.com/MustardSeedNetworks/seed/commit/8eafc62b4bb98eaa272b456c6715ee1343136681))
* **main:** release 0.213.51 ([#2365](https://github.com/MustardSeedNetworks/seed/issues/2365)) ([1ff2e75](https://github.com/MustardSeedNetworks/seed/commit/1ff2e75e50474e5eaff52e62b486f52476940198))
* **main:** release 0.213.6 ([#2001](https://github.com/MustardSeedNetworks/seed/issues/2001)) ([7888475](https://github.com/MustardSeedNetworks/seed/commit/78884754b813b5d147a4489432644f2b8986d9f8))
* **main:** release 0.213.7 ([#2003](https://github.com/MustardSeedNetworks/seed/issues/2003)) ([f911a63](https://github.com/MustardSeedNetworks/seed/commit/f911a6337bee8944cc3c5b1ffbfc1c2745b8597a))
* **main:** release 0.213.8 ([#2007](https://github.com/MustardSeedNetworks/seed/issues/2007)) ([a4eac48](https://github.com/MustardSeedNetworks/seed/commit/a4eac4897b8e1c594a43df1e987d2887957bb271))
* **main:** release 0.213.9 ([#2010](https://github.com/MustardSeedNetworks/seed/issues/2010)) ([6658947](https://github.com/MustardSeedNetworks/seed/commit/6658947c098ba32aa1c759c9eccb5fff52c50982))
* **npm:** soak package releases for seven days before resolving them ([#2246](https://github.com/MustardSeedNetworks/seed/issues/2246)) ([6232407](https://github.com/MustardSeedNetworks/seed/commit/6232407aee696223cd9cbed295eea670718d958c))
* onboard Renovate via shared org preset ([#1750](https://github.com/MustardSeedNetworks/seed/issues/1750)) ([b98dfdc](https://github.com/MustardSeedNetworks/seed/commit/b98dfdcb2a9109a5c80398a78ea7c56c54ddc0fe))
* **release:** drop the no-op trigger-release job ([#1891](https://github.com/MustardSeedNetworks/seed/issues/1891)) ([173fee3](https://github.com/MustardSeedNetworks/seed/commit/173fee3a93b254aff16cf820551d9b2c6c3ca338))
* **release:** expose release train metadata ([#1693](https://github.com/MustardSeedNetworks/seed/issues/1693)) ([58c79fc](https://github.com/MustardSeedNetworks/seed/commit/58c79fc26b96d19c213afc4773dcf54e65d7212e))
* remove dead SNMPCollector.CollectBatch and CollectorResult ([#1930](https://github.com/MustardSeedNetworks/seed/issues/1930)) ([c73087c](https://github.com/MustardSeedNetworks/seed/commit/c73087c5b736fc3f64acff6121e28f570970e57d))
* remove five superseded packages and three empty ones ([#2136](https://github.com/MustardSeedNetworks/seed/issues/2136)) ([a361e41](https://github.com/MustardSeedNetworks/seed/commit/a361e41afc54d02e7de055510832b45613843997))
* remove Wi-Fi survey UI, docs, and CLI help ([#1936](https://github.com/MustardSeedNetworks/seed/issues/1936)) ([3cec13c](https://github.com/MustardSeedNetworks/seed/commit/3cec13c814b2a4955586f468d976caf15ca72cf3))
* rename additionalSubnets to targetNetworks throughout ([#2293](https://github.com/MustardSeedNetworks/seed/issues/2293)) ([348a675](https://github.com/MustardSeedNetworks/seed/commit/348a675ce05dc90fb394dec57e6ebe89738336e0))
* **settings:** document theme as a client-only preference, drop dead STORAGE_KEYS ([#2053](https://github.com/MustardSeedNetworks/seed/issues/2053)) ([fb9448c](https://github.com/MustardSeedNetworks/seed/commit/fb9448c5090932eea14cb057dda17773bacc4604))
* **ts:** adopt verbatimModuleSyntax and gate the fleet's strictness contract ([#1988](https://github.com/MustardSeedNetworks/seed/issues/1988)) ([6d2c696](https://github.com/MustardSeedNetworks/seed/commit/6d2c6965cbb9e635b0e8da74eb9ccc534a8265fa))
* **ts:** turn on noUncheckedIndexedAccess across seed's UI ([#1986](https://github.com/MustardSeedNetworks/seed/issues/1986)) ([a8876ae](https://github.com/MustardSeedNetworks/seed/commit/a8876aecf378a505e8aafc8fd4f2a73ca9e08853)), closes [#1947](https://github.com/MustardSeedNetworks/seed/issues/1947)
* **ui:** re-enable the biome rules [#1070](https://github.com/MustardSeedNetworks/seed/issues/1070) turned off to go green ([#2292](https://github.com/MustardSeedNetworks/seed/issues/2292)) ([473fae1](https://github.com/MustardSeedNetworks/seed/commit/473fae13679ae2f4e46e79bf9fe01cd3b8fef9c5)), closes [#1087](https://github.com/MustardSeedNetworks/seed/issues/1087)
* **ui:** replace eslint references with biome ([#1695](https://github.com/MustardSeedNetworks/seed/issues/1695)) ([139b5d5](https://github.com/MustardSeedNetworks/seed/commit/139b5d5a552aeda50cc6ec4721736ef7f835d297))
* **ui:** use the spacing and flex family classes instead of raw utilities ([#2297](https://github.com/MustardSeedNetworks/seed/issues/2297)) ([df5b52c](https://github.com/MustardSeedNetworks/seed/commit/df5b52c5a20bab6429fa54c6403aa8440074229b))
* un-fake the revive doc-comment gate and satisfy it ([#1905](https://github.com/MustardSeedNetworks/seed/issues/1905)) ([a6643c0](https://github.com/MustardSeedNetworks/seed/commit/a6643c02dfc779a79af91201ffc57fd02ce5d756))

## [0.213.51](https://github.com/MustardSeedNetworks/seed/compare/v0.213.50...v0.213.51) (2026-09-04)


### Bug Fixes

* **api:** the iperf server route answered 405 to every method it declared ([#2397](https://github.com/MustardSeedNetworks/seed/issues/2397)) ([748a71b](https://github.com/MustardSeedNetworks/seed/commit/748a71b3810e0de0d0c11bd7531dbdb4c3e63db5)), closes [#1254](https://github.com/MustardSeedNetworks/seed/issues/1254)
* **auth:** emit reason=role on auth.forbidden so the fleet SIEM split works ([#2386](https://github.com/MustardSeedNetworks/seed/issues/2386)) ([055300b](https://github.com/MustardSeedNetworks/seed/commit/055300b4e316e8d1bd1c506024ab1156305e139c)), closes [#2385](https://github.com/MustardSeedNetworks/seed/issues/2385)
* **cmd:** create the database directory and never build reporting without one ([#2382](https://github.com/MustardSeedNetworks/seed/issues/2382)) ([7885284](https://github.com/MustardSeedNetworks/seed/commit/78852842c432a827c547813410f4ac2b98dc0a38)), closes [#2380](https://github.com/MustardSeedNetworks/seed/issues/2380)
* **config:** strip removed keys instead of crash-looping the daemon on upgrade ([#2381](https://github.com/MustardSeedNetworks/seed/issues/2381)) ([fa435d5](https://github.com/MustardSeedNetworks/seed/commit/fa435d521b48c991bbbcbd926ffaa652f55695a2))
* **e2e:** assert the login error, not any alert ([#2360](https://github.com/MustardSeedNetworks/seed/issues/2360)) ([91d97d7](https://github.com/MustardSeedNetworks/seed/commit/91d97d733f9a50c61a9ef653cd5d11331b0f255e)), closes [#2359](https://github.com/MustardSeedNetworks/seed/issues/2359)
* **ui,auth:** unbrick MFA login and route every mutating call through the CSRF client ([#2392](https://github.com/MustardSeedNetworks/seed/issues/2392)) ([4cfcbd0](https://github.com/MustardSeedNetworks/seed/commit/4cfcbd0d3879eacb971b3b412e97db3f3fdaed30))
* **ui:** implement the WebAuthn ceremony, so "Add a passkey" enrols something ([#2398](https://github.com/MustardSeedNetworks/seed/issues/2398)) ([82ba8d1](https://github.com/MustardSeedNetworks/seed/commit/82ba8d160c25b60cbc74b0d8f1277970704b3d65)), closes [#2391](https://github.com/MustardSeedNetworks/seed/issues/2391)
* **ui:** send the CSRF token on report generate and delete, and ratchet raw fetch ([#2390](https://github.com/MustardSeedNetworks/seed/issues/2390)) ([1f10fcc](https://github.com/MustardSeedNetworks/seed/commit/1f10fcc916c5e2fecb68792b5d2e19ce6b8cfa3b)), closes [#2389](https://github.com/MustardSeedNetworks/seed/issues/2389)


### Documentation

* **ci:** correct the golangci-lint version CI.md tells you to run ([#2370](https://github.com/MustardSeedNetworks/seed/issues/2370)) ([7dc16ec](https://github.com/MustardSeedNetworks/seed/commit/7dc16ecf2b18168d0b6ae4714f86709499f7997c)), closes [#2369](https://github.com/MustardSeedNetworks/seed/issues/2369)
* clear the markdown debt that fails the docs gate on any touched file ([#2402](https://github.com/MustardSeedNetworks/seed/issues/2402)) ([b62478a](https://github.com/MustardSeedNetworks/seed/commit/b62478aedba35e2f6403594492300feda97ec06b)), closes [#2401](https://github.com/MustardSeedNetworks/seed/issues/2401)


### Tests

* **api:** drive one session end to end over the production TLS listener ([#2379](https://github.com/MustardSeedNetworks/seed/issues/2379)) ([803b007](https://github.com/MustardSeedNetworks/seed/commit/803b007d0b40de7a5b7bdff0a2ba9601d1cd8353)), closes [#2378](https://github.com/MustardSeedNetworks/seed/issues/2378)
* make the 52 tests that could not fail actually assert something ([#2376](https://github.com/MustardSeedNetworks/seed/issues/2376)) ([3e88abd](https://github.com/MustardSeedNetworks/seed/commit/3e88abdb15ffcd14f87806a343375d921633da06))


### Continuous Integration

* give each main commit its own concurrency group ([#2357](https://github.com/MustardSeedNetworks/seed/issues/2357)) ([80dc220](https://github.com/MustardSeedNetworks/seed/commit/80dc2206fca64368a7bc83fb30817be8a66baa8e)), closes [#2356](https://github.com/MustardSeedNetworks/seed/issues/2356)
* **oui:** open the refresh PR with the msn-ci-bot App token ([#2364](https://github.com/MustardSeedNetworks/seed/issues/2364)) ([993975a](https://github.com/MustardSeedNetworks/seed/commit/993975a86da19d53f9d53402de4fe53b04c6225e)), closes [#2362](https://github.com/MustardSeedNetworks/seed/issues/2362)
* retry npm audit when the advisory endpoint is the thing that failed ([#2396](https://github.com/MustardSeedNetworks/seed/issues/2396)) ([50d1004](https://github.com/MustardSeedNetworks/seed/commit/50d10044972ebd25667f7db348000dbf9ed15e9b)), closes [#2387](https://github.com/MustardSeedNetworks/seed/issues/2387)
* wire the shared dependency-review gate into CI ([#2368](https://github.com/MustardSeedNetworks/seed/issues/2368)) ([561b456](https://github.com/MustardSeedNetworks/seed/commit/561b456559d14ad776ecc5625ee26be098756d46)), closes [#2367](https://github.com/MustardSeedNetworks/seed/issues/2367)


### Miscellaneous

* **deps:** lock file maintenance ([#2355](https://github.com/MustardSeedNetworks/seed/issues/2355)) ([0f83dfa](https://github.com/MustardSeedNetworks/seed/commit/0f83dfa500b321689411f618a9e9d9d0ddf6ce85))
* **deps:** lock file maintenance ([#2373](https://github.com/MustardSeedNetworks/seed/issues/2373)) ([8afd30c](https://github.com/MustardSeedNetworks/seed/commit/8afd30c1a0b5186e933f2b845d00df8871cdeefa))
* **deps:** lock file maintenance ([#2400](https://github.com/MustardSeedNetworks/seed/issues/2400)) ([87ca6ad](https://github.com/MustardSeedNetworks/seed/commit/87ca6adaac0df7fd95c54db3ee348c674c1643bd))
* **deps:** lock file maintenance ([#2404](https://github.com/MustardSeedNetworks/seed/issues/2404)) ([b973dcc](https://github.com/MustardSeedNetworks/seed/commit/b973dccf39425fc3dfa6f94df584b6232704ece1))
* **deps:** update dependency @biomejs/biome to v2.5.11 ([#2358](https://github.com/MustardSeedNetworks/seed/issues/2358)) ([38dfc3f](https://github.com/MustardSeedNetworks/seed/commit/38dfc3f283225e486c7b0bbb161ec6e64dfe1224))
* **deps:** update dependency @vitejs/plugin-react to v6.1.1 ([#2384](https://github.com/MustardSeedNetworks/seed/issues/2384)) ([c069866](https://github.com/MustardSeedNetworks/seed/commit/c06986688cd69b542e3d5b51af679ebf28be7eb7))

## [0.213.50](https://github.com/MustardSeedNetworks/seed/compare/v0.213.49...v0.213.50) (2026-09-03)


### Bug Fixes

* **license:** delete eight catalogue strings with no boundary behind them ([#2350](https://github.com/MustardSeedNetworks/seed/issues/2350)) ([850bbff](https://github.com/MustardSeedNetworks/seed/commit/850bbff77740f4921fdbc76bc13047ed321a8626))


### Miscellaneous

* delete the update service ([#2354](https://github.com/MustardSeedNetworks/seed/issues/2354)) ([5bdfe4d](https://github.com/MustardSeedNetworks/seed/commit/5bdfe4d72dcc740adec04b3dd5f607cb6864cd22))
* **deps:** lock file maintenance ([#2344](https://github.com/MustardSeedNetworks/seed/issues/2344)) ([c7b47a4](https://github.com/MustardSeedNetworks/seed/commit/c7b47a403a6fe926ccb9463275c7893224e924cb))
* **deps:** update dependency @testing-library/react to v16.3.3 ([#2349](https://github.com/MustardSeedNetworks/seed/issues/2349)) ([a39f6ff](https://github.com/MustardSeedNetworks/seed/commit/a39f6ff3f577b14ac7d316d42aca73506f918c53))

## [0.213.49](https://github.com/MustardSeedNetworks/seed/compare/v0.213.48...v0.213.49) (2026-09-03)


### Features

* **ui:** tell the operator when a platform cannot do something ([#2315](https://github.com/MustardSeedNetworks/seed/issues/2315)) ([3167902](https://github.com/MustardSeedNetworks/seed/commit/316790225032f7978d9ff7fbfecc5b686df53298))

## [0.213.48](https://github.com/MustardSeedNetworks/seed/compare/v0.213.47...v0.213.48) (2026-09-03)


### Features

* **discovery:** accumulate repeated traces, and match replies to probes ([#2319](https://github.com/MustardSeedNetworks/seed/issues/2319)) ([69a4402](https://github.com/MustardSeedNetworks/seed/commit/69a4402af5969fa8909647cfdd5a2b59ff636fcd))
* **discovery:** discover the path MTU, and say when the answer is a guess ([#2321](https://github.com/MustardSeedNetworks/seed/issues/2321)) ([d6840d6](https://github.com/MustardSeedNetworks/seed/commit/d6840d6ad007879f19747ed43d8ebf944a453ae3))
* **discovery:** enumerate the routes a load balancer is actually using ([#2323](https://github.com/MustardSeedNetworks/seed/issues/2323)) ([26f4b24](https://github.com/MustardSeedNetworks/seed/commit/26f4b2466890652daa3cc4ef3d8eb365d70a060a))
* **network:** expose this device's own neighbour cache ([#2313](https://github.com/MustardSeedNetworks/seed/issues/2313)) ([b2bda1e](https://github.com/MustardSeedNetworks/seed/commit/b2bda1e07ad05913d76acc0a84b65f1e896ab892))
* **path:** run continuous path monitoring as a cancellable job ([#2320](https://github.com/MustardSeedNetworks/seed/issues/2320)) ([baffb8c](https://github.com/MustardSeedNetworks/seed/commit/baffb8c529b71afaa1bef84acf84904e3c1f10bf))
* **security:** add the insecure port scan card ([#2309](https://github.com/MustardSeedNetworks/seed/issues/2309)) ([fb140b3](https://github.com/MustardSeedNetworks/seed/commit/fb140b39e173d32e8417a9a074848715adba4422)), closes [#347](https://github.com/MustardSeedNetworks/seed/issues/347)
* **snmp:** discover IPv6 neighbours, and pick an address worth storing ([#2329](https://github.com/MustardSeedNetworks/seed/issues/2329)) ([acfb02a](https://github.com/MustardSeedNetworks/seed/commit/acfb02a65a6e79714a628e5fd7365133befad649)), closes [#1371](https://github.com/MustardSeedNetworks/seed/issues/1371)
* **ui:** hold the UI to the 480px minimum it publishes ([#2317](https://github.com/MustardSeedNetworks/seed/issues/2317)) ([ef2793f](https://github.com/MustardSeedNetworks/seed/commit/ef2793f80a25392964592b89c913255bced25d62))


### Bug Fixes

* **api:** route the profiles API to its handler ([#2331](https://github.com/MustardSeedNetworks/seed/issues/2331)) ([50d2546](https://github.com/MustardSeedNetworks/seed/commit/50d2546e78e94cb33b06541d324df78561c96433)), closes [#2330](https://github.com/MustardSeedNetworks/seed/issues/2330)
* **discovery:** read the macOS IPv4 neighbour cache ([#2341](https://github.com/MustardSeedNetworks/seed/issues/2341)) ([0dc43f4](https://github.com/MustardSeedNetworks/seed/commit/0dc43f46af81219f8490e20dfd9bbe769a0a9db5))
* **discovery:** stop closing the L2 capture at the moment it matters ([#2324](https://github.com/MustardSeedNetworks/seed/issues/2324)) ([8ad9d62](https://github.com/MustardSeedNetworks/seed/commit/8ad9d622e56c92b8df7093c37faf00f02bd96377)), closes [#323](https://github.com/MustardSeedNetworks/seed/issues/323)


### Tests

* **ui:** assert the API token panel's copy in both locales ([#2342](https://github.com/MustardSeedNetworks/seed/issues/2342)) ([c4e64f0](https://github.com/MustardSeedNetworks/seed/commit/c4e64f0f896d7036f1bad151de32991759dbbfaa))


### Continuous Integration

* route-consumer and feature-catalog gates ([#2328](https://github.com/MustardSeedNetworks/seed/issues/2328)) ([341cb74](https://github.com/MustardSeedNetworks/seed/commit/341cb7479876220c83d7e00c3c932ab1968e7cf9))


### Miscellaneous

* **deps:** lock file maintenance ([#2332](https://github.com/MustardSeedNetworks/seed/issues/2332)) ([cdc1443](https://github.com/MustardSeedNetworks/seed/commit/cdc144351aee6d7d58c9ab636c3524fc45baf354))
* **deps:** lock file maintenance ([#2333](https://github.com/MustardSeedNetworks/seed/issues/2333)) ([fdafa33](https://github.com/MustardSeedNetworks/seed/commit/fdafa332f6fbc5fe227617e72ec6e9c66dee7a1b))
* **deps:** lock file maintenance ([#2340](https://github.com/MustardSeedNetworks/seed/issues/2340)) ([ec1c55d](https://github.com/MustardSeedNetworks/seed/commit/ec1c55d2d0f3715e12b20a2be25f972b9ccf7e78))
* **deps:** refresh Go and Node dependencies to latest ([#2335](https://github.com/MustardSeedNetworks/seed/issues/2335)) ([6da45a4](https://github.com/MustardSeedNetworks/seed/commit/6da45a46c822d4f41ebadc4287781374d1961974)), closes [#2334](https://github.com/MustardSeedNetworks/seed/issues/2334)
* **deps:** update dependency @biomejs/biome to v2.5.11 ([#2338](https://github.com/MustardSeedNetworks/seed/issues/2338)) ([fcdb294](https://github.com/MustardSeedNetworks/seed/commit/fcdb2940bbd8610f663070b604cac8163d4eab00))
* **deps:** update dependency lint-staged to v17.4.1 ([#2339](https://github.com/MustardSeedNetworks/seed/issues/2339)) ([568cd4a](https://github.com/MustardSeedNetworks/seed/commit/568cd4a148e14e3dcfe5fe056e1d95756a6864bd))

## [0.213.47](https://github.com/MustardSeedNetworks/seed/compare/v0.213.46...v0.213.47) (2026-09-02)


### Bug Fixes

* **ui:** restore the fractional spacing classes [#2297](https://github.com/MustardSeedNetworks/seed/issues/2297) corrupted ([#2316](https://github.com/MustardSeedNetworks/seed/issues/2316)) ([2d9b327](https://github.com/MustardSeedNetworks/seed/commit/2d9b32726ed235338f74069182be2ea8cc824130))

## [0.213.46](https://github.com/MustardSeedNetworks/seed/compare/v0.213.45...v0.213.46) (2026-09-02)


### Features

* **capabilities:** make the platform support matrix a build artifact ([#2310](https://github.com/MustardSeedNetworks/seed/issues/2310)) ([6e31aad](https://github.com/MustardSeedNetworks/seed/commit/6e31aad15365be6a51797a2835c02bf44ced8826))


### Bug Fixes

* **e2e:** navigate instead of reloading in the auth-persistence test ([#2312](https://github.com/MustardSeedNetworks/seed/issues/2312)) ([a76c667](https://github.com/MustardSeedNetworks/seed/commit/a76c667b8119e36b93d418f5bbdac0e55a8b5c5f))

## [0.213.45](https://github.com/MustardSeedNetworks/seed/compare/v0.213.44...v0.213.45) (2026-09-02)


### Bug Fixes

* **ui:** show a viewer one explanation instead of an unreadable drawer ([#2308](https://github.com/MustardSeedNetworks/seed/issues/2308)) ([7fab154](https://github.com/MustardSeedNetworks/seed/commit/7fab154c6d93121b3c8e86ea71c01101073cf866))

## [0.213.44](https://github.com/MustardSeedNetworks/seed/compare/v0.213.43...v0.213.44) (2026-09-02)


### Features

* **security:** add the guest-network audit target editor ([#2301](https://github.com/MustardSeedNetworks/seed/issues/2301)) ([c3132c1](https://github.com/MustardSeedNetworks/seed/commit/c3132c13a5685a0831391cfffdb7cd847def55ca))


### Bug Fixes

* **config:** size interface lists without an overflowable expression ([#2306](https://github.com/MustardSeedNetworks/seed/issues/2306)) ([a4e05f9](https://github.com/MustardSeedNetworks/seed/commit/a4e05f973eb6bd6d8f426844b515498629db7955))

## [0.213.43](https://github.com/MustardSeedNetworks/seed/compare/v0.213.42...v0.213.43) (2026-09-02)


### Features

* **dhcp:** expose forced lease renewal ([#2276](https://github.com/MustardSeedNetworks/seed/issues/2276)) ([e1ae3ac](https://github.com/MustardSeedNetworks/seed/commit/e1ae3ace2b6f7258f41c63db1bfda57249c8bfc4))
* **netif:** reject static IP configurations that cannot work ([#2300](https://github.com/MustardSeedNetworks/seed/issues/2300)) ([6cf36d2](https://github.com/MustardSeedNetworks/seed/commit/6cf36d26610197090122a01cc1a99630919c15c4)), closes [#50](https://github.com/MustardSeedNetworks/seed/issues/50)


### Bug Fixes

* **config:** migrate renamed keys instead of refusing to start ([#2303](https://github.com/MustardSeedNetworks/seed/issues/2303)) ([1870f82](https://github.com/MustardSeedNetworks/seed/commit/1870f8216f608835b55347d5abea0f9aae3691a5)), closes [#2302](https://github.com/MustardSeedNetworks/seed/issues/2302)
* **discovery:** format LLDP chassis and port ids by their subtype ([#2289](https://github.com/MustardSeedNetworks/seed/issues/2289)) ([c4e2507](https://github.com/MustardSeedNetworks/seed/commit/c4e25075266d48ba9ca614e66b6883866af9effe)), closes [#1932](https://github.com/MustardSeedNetworks/seed/issues/1932)
* **e2e:** reload through the same settle the login path already uses ([#2304](https://github.com/MustardSeedNetworks/seed/issues/2304)) ([735dfcf](https://github.com/MustardSeedNetworks/seed/commit/735dfcf67e900911a3adc6a5f00968f631025edf)), closes [#2285](https://github.com/MustardSeedNetworks/seed/issues/2285)
* **e2e:** repair disableAnimations and drop reloads from theme spec ([#2283](https://github.com/MustardSeedNetworks/seed/issues/2283)) ([81974b1](https://github.com/MustardSeedNetworks/seed/commit/81974b1f3a883f84058168136afd7d59a86aae07))
* **network:** return and render the host's real DNS servers ([#2288](https://github.com/MustardSeedNetworks/seed/issues/2288)) ([da4d161](https://github.com/MustardSeedNetworks/seed/commit/da4d161f156fc6b3a7494c92d7ee6f6c48d91b85))
* **ui:** gate the SSO panel and the Wi-Fi connection controls by role ([#2298](https://github.com/MustardSeedNetworks/seed/issues/2298)) ([745ce03](https://github.com/MustardSeedNetworks/seed/commit/745ce034bda52cc840b6d4e71000411213186786))


### Tests

* **i18n:** assert real locale copy on the cards an operator reads first ([#2295](https://github.com/MustardSeedNetworks/seed/issues/2295)) ([6289194](https://github.com/MustardSeedNetworks/seed/commit/6289194b1f1b56483bad72bf8ed8c8ca046813de))


### Miscellaneous

* **dhcp:** drop the Windows DHCP helpers nothing calls ([#2290](https://github.com/MustardSeedNetworks/seed/issues/2290)) ([6b6b690](https://github.com/MustardSeedNetworks/seed/commit/6b6b69097f16cd4fae7d1567a616332283ab7395)), closes [#2275](https://github.com/MustardSeedNetworks/seed/issues/2275)
* rename additionalSubnets to targetNetworks throughout ([#2293](https://github.com/MustardSeedNetworks/seed/issues/2293)) ([348a675](https://github.com/MustardSeedNetworks/seed/commit/348a675ce05dc90fb394dec57e6ebe89738336e0))
* **ui:** re-enable the biome rules [#1070](https://github.com/MustardSeedNetworks/seed/issues/1070) turned off to go green ([#2292](https://github.com/MustardSeedNetworks/seed/issues/2292)) ([473fae1](https://github.com/MustardSeedNetworks/seed/commit/473fae13679ae2f4e46e79bf9fe01cd3b8fef9c5)), closes [#1087](https://github.com/MustardSeedNetworks/seed/issues/1087)
* **ui:** use the spacing and flex family classes instead of raw utilities ([#2297](https://github.com/MustardSeedNetworks/seed/issues/2297)) ([df5b52c](https://github.com/MustardSeedNetworks/seed/commit/df5b52c5a20bab6429fa54c6403aa8440074229b))

## [0.213.42](https://github.com/MustardSeedNetworks/seed/compare/v0.213.41...v0.213.42) (2026-09-01)


### Bug Fixes

* **a11y:** name the modals and the channel-graph paths ([#2280](https://github.com/MustardSeedNetworks/seed/issues/2280)) ([1715881](https://github.com/MustardSeedNetworks/seed/commit/1715881f0e58e19bc7ce3554f89b08acaa38e766)), closes [#2099](https://github.com/MustardSeedNetworks/seed/issues/2099)
* **api:** keep licence activation state out of the real config directory ([#2267](https://github.com/MustardSeedNetworks/seed/issues/2267)) ([2f80dc8](https://github.com/MustardSeedNetworks/seed/commit/2f80dc8cccaf4407aa724f4169615a2d96439afa)), closes [#2155](https://github.com/MustardSeedNetworks/seed/issues/2155)
* **auth:** stop the mount probe clearing a login's loading state ([#2266](https://github.com/MustardSeedNetworks/seed/issues/2266)) ([fcded18](https://github.com/MustardSeedNetworks/seed/commit/fcded1868d3dcb68d514af10dbf2200936766522)), closes [#2256](https://github.com/MustardSeedNetworks/seed/issues/2256)
* **ci:** make the issue-title gate clear itself and accept the house style ([#2269](https://github.com/MustardSeedNetworks/seed/issues/2269)) ([cce3f09](https://github.com/MustardSeedNetworks/seed/commit/cce3f09b83f1a4b2df9100697b45742dc5df84d4))
* **discovery:** read the IPv6 neighbour table on macOS ([#2271](https://github.com/MustardSeedNetworks/seed/issues/2271)) ([c9af7bc](https://github.com/MustardSeedNetworks/seed/commit/c9af7bc1bc0ba693498a4a96b22ef8ae717c31aa)), closes [#2089](https://github.com/MustardSeedNetworks/seed/issues/2089)
* **discovery:** read the real IPv6 neighbour table on Windows ([#2270](https://github.com/MustardSeedNetworks/seed/issues/2270)) ([dcaa6af](https://github.com/MustardSeedNetworks/seed/commit/dcaa6afb6124f062f2cb857332db9c9ff1e90b2e)), closes [#2174](https://github.com/MustardSeedNetworks/seed/issues/2174)
* **ui:** stop NaN and Infinity reaching the screen as text ([#2268](https://github.com/MustardSeedNetworks/seed/issues/2268)) ([4c5ff0d](https://github.com/MustardSeedNetworks/seed/commit/4c5ff0deca82108b66f36a4851c9949e3e63026b)), closes [#775](https://github.com/MustardSeedNetworks/seed/issues/775)


### Documentation

* **adr:** record that syscalls are preferred over shelling out ([#2277](https://github.com/MustardSeedNetworks/seed/issues/2277)) ([ef839aa](https://github.com/MustardSeedNetworks/seed/commit/ef839aaaaf9025e42e3ec384945621a9b27f4d06))


### Tests

* **discovery:** cover the scoping, chunking and copy invariants ([#2278](https://github.com/MustardSeedNetworks/seed/issues/2278)) ([5436959](https://github.com/MustardSeedNetworks/seed/commit/543695934b504e16bec17b4cb9d72e0a409ae698)), closes [#55](https://github.com/MustardSeedNetworks/seed/issues/55)
* **i18n:** fail the test that renders an unresolved key ([#2279](https://github.com/MustardSeedNetworks/seed/issues/2279)) ([250ea52](https://github.com/MustardSeedNetworks/seed/commit/250ea527757ae3623167e0a38187e016849f7a09))


### Continuous Integration

* never cancel a CI run on main ([#2264](https://github.com/MustardSeedNetworks/seed/issues/2264)) ([aeac902](https://github.com/MustardSeedNetworks/seed/commit/aeac902f0d935b8e519f2b946daaea4d0605a45d))
* retry the benchstat install and prove the retry fails closed ([#2273](https://github.com/MustardSeedNetworks/seed/issues/2273)) ([16484ab](https://github.com/MustardSeedNetworks/seed/commit/16484ab3d6ee484d1ec1d23315b1d63ba9a9743f)), closes [#2159](https://github.com/MustardSeedNetworks/seed/issues/2159)
* run the package-reachability gate on pull requests ([#2274](https://github.com/MustardSeedNetworks/seed/issues/2274)) ([0223f53](https://github.com/MustardSeedNetworks/seed/commit/0223f53f5013c1a06c6ab1993d831f81ba265b5a)), closes [#2138](https://github.com/MustardSeedNetworks/seed/issues/2138)


### Miscellaneous

* **deps:** lock file maintenance ([#2243](https://github.com/MustardSeedNetworks/seed/issues/2243)) ([aee9960](https://github.com/MustardSeedNetworks/seed/commit/aee99602044a36e022ca85dbb3435ddda2335779))
* **deps:** lock file maintenance ([#2281](https://github.com/MustardSeedNetworks/seed/issues/2281)) ([d579cb7](https://github.com/MustardSeedNetworks/seed/commit/d579cb7f09a046f97cfc60ce5238a754c9a74a71))

## [0.213.41](https://github.com/MustardSeedNetworks/seed/compare/v0.213.40...v0.213.41) (2026-08-31)


### Bug Fixes

* **auth:** give the login request a deadline ([#2248](https://github.com/MustardSeedNetworks/seed/issues/2248)) ([70ea683](https://github.com/MustardSeedNetworks/seed/commit/70ea68356da481d66a81ff9042289c091dd68fa3))
* **deps:** update dependency @tanstack/react-query to v5.102.6 ([#2225](https://github.com/MustardSeedNetworks/seed/issues/2225)) ([69e3097](https://github.com/MustardSeedNetworks/seed/commit/69e30979334f1c5438f366e0f01a1b2676e2b89c))
* **deps:** update dependency @tanstack/react-query to v5.102.7 ([#2232](https://github.com/MustardSeedNetworks/seed/issues/2232)) ([c156565](https://github.com/MustardSeedNetworks/seed/commit/c15656501cb8841e2d7cfb4244cf3d817c6f69bb))
* **deps:** update dependency @tanstack/react-query to v5.102.8 ([#2240](https://github.com/MustardSeedNetworks/seed/issues/2240)) ([c52555c](https://github.com/MustardSeedNetworks/seed/commit/c52555cf942ede56179a1203db23e2f6056774bf))
* **dhcp:** resolve the interface name before it reaches the lease-file path ([#2231](https://github.com/MustardSeedNetworks/seed/issues/2231)) ([d92d570](https://github.com/MustardSeedNetworks/seed/commit/d92d570a1ae422b1c8fbf691ac9155371761e9ef)), closes [#2230](https://github.com/MustardSeedNetworks/seed/issues/2230)
* **e2e:** stop pointing the local run at a port nothing listens on ([#2250](https://github.com/MustardSeedNetworks/seed/issues/2250)) ([a4e8c5a](https://github.com/MustardSeedNetworks/seed/commit/a4e8c5acc881cb7dbfedf4d5d2e12b6c4fdf1597))
* **iperf:** reap the child a failed server start kills, and test the manager ([#2239](https://github.com/MustardSeedNetworks/seed/issues/2239)) ([45de564](https://github.com/MustardSeedNetworks/seed/commit/45de564c33f76269a4c54ab302ae2ce00b99b26d))
* **iperf:** stop a stale monitor clearing the restarted server's status ([#2259](https://github.com/MustardSeedNetworks/seed/issues/2259)) ([8aa1cd1](https://github.com/MustardSeedNetworks/seed/commit/8aa1cd1129c985ab8a2590424967e1aebe9d0f43))


### Tests

* make three unfailable seed tests fail on the behaviour they name ([#2255](https://github.com/MustardSeedNetworks/seed/issues/2255)) ([d2cc826](https://github.com/MustardSeedNetworks/seed/commit/d2cc8263deafb176b1b7691da089e77b7b0e278a))
* turn off Node's unused webstorage global instead of warning per file ([#2219](https://github.com/MustardSeedNetworks/seed/issues/2219)) ([3112d96](https://github.com/MustardSeedNetworks/seed/commit/3112d9666783df389c22ca6e9d36a3fce3bd0354)), closes [#2218](https://github.com/MustardSeedNetworks/seed/issues/2218)


### Continuous Integration

* delete the provenance-backfill release path ([#2235](https://github.com/MustardSeedNetworks/seed/issues/2235)) ([44e6c4c](https://github.com/MustardSeedNetworks/seed/commit/44e6c4c78b32c32fe9c81fa9751b75ef4f51b4bf)), closes [#2234](https://github.com/MustardSeedNetworks/seed/issues/2234)
* fail the build on open High CodeQL alerts ([#2237](https://github.com/MustardSeedNetworks/seed/issues/2237)) ([c8c6c22](https://github.com/MustardSeedNetworks/seed/commit/c8c6c22ecc551237aa8f52a606df4626b2171d16)), closes [#2236](https://github.com/MustardSeedNetworks/seed/issues/2236)
* make release builds reproducible ([#2261](https://github.com/MustardSeedNetworks/seed/issues/2261)) ([f2e02b1](https://github.com/MustardSeedNetworks/seed/commit/f2e02b138c4569e26d7ff55d6c4643426832fff0))
* mock the Storybook provider bootstrap and gate on console noise ([#2257](https://github.com/MustardSeedNetworks/seed/issues/2257)) ([b528978](https://github.com/MustardSeedNetworks/seed/commit/b5289787d7a2341a67141b879a597b044e83ee27))
* reconcile the changelog against the commits each tag contains ([#2220](https://github.com/MustardSeedNetworks/seed/issues/2220)) ([6b399f0](https://github.com/MustardSeedNetworks/seed/commit/6b399f09dc4bce729a96cfc720f0dee1ecd7ba85)), closes [#2213](https://github.com/MustardSeedNetworks/seed/issues/2213)
* require a pushed tag for a real release ([#2229](https://github.com/MustardSeedNetworks/seed/issues/2229)) ([c4aa777](https://github.com/MustardSeedNetworks/seed/commit/c4aa777378df443ea3216c6cbd6161b5b9905aea)), closes [#2228](https://github.com/MustardSeedNetworks/seed/issues/2228)
* stop checkout persisting credentials into the workspace ([#2242](https://github.com/MustardSeedNetworks/seed/issues/2242)) ([9196341](https://github.com/MustardSeedNetworks/seed/commit/9196341f55f4a9d337b2a3212808f7e580cd20e2)), closes [#2241](https://github.com/MustardSeedNetworks/seed/issues/2241)


### Miscellaneous

* **deps:** lock file maintenance ([#2221](https://github.com/MustardSeedNetworks/seed/issues/2221)) ([167aa9a](https://github.com/MustardSeedNetworks/seed/commit/167aa9ababbb04b763cc2b32556cf80ec58c0bef))
* **deps:** lock file maintenance ([#2223](https://github.com/MustardSeedNetworks/seed/issues/2223)) ([d8efacc](https://github.com/MustardSeedNetworks/seed/commit/d8efaccec5ac66020dbe57e38587eb1b6e1362a1))
* **deps:** update actions/checkout action to v5.1.0 ([#2253](https://github.com/MustardSeedNetworks/seed/issues/2253)) ([e7d38db](https://github.com/MustardSeedNetworks/seed/commit/e7d38db5ae445c15174ced115f429029566dd999))
* **deps:** update dependency @biomejs/biome to v2.5.11 ([#2251](https://github.com/MustardSeedNetworks/seed/issues/2251)) ([4580213](https://github.com/MustardSeedNetworks/seed/commit/45802137c68b084919cf66f95578e517923e58bb))
* **deps:** update dependency @biomejs/biome to v2.5.11 ([#2252](https://github.com/MustardSeedNetworks/seed/issues/2252)) ([4165c9f](https://github.com/MustardSeedNetworks/seed/commit/4165c9f83549b619548261fe9fa313ccca3912a8))
* **deps:** update dependency @types/node to v26.4.0 ([#2226](https://github.com/MustardSeedNetworks/seed/issues/2226)) ([8cc2d8b](https://github.com/MustardSeedNetworks/seed/commit/8cc2d8b7a0adebee1eed9cfb8685d4f0059629b7))
* **deps:** update dependency js-yaml to v5.4.1 ([#2224](https://github.com/MustardSeedNetworks/seed/issues/2224)) ([2bc73d5](https://github.com/MustardSeedNetworks/seed/commit/2bc73d532d42ed506bcb6260dec5bd3384b706a8))
* **deps:** update dependency lint-staged to v17.4.1 ([#2233](https://github.com/MustardSeedNetworks/seed/issues/2233)) ([1158935](https://github.com/MustardSeedNetworks/seed/commit/115893566a1a2578c76f020b11dff25b5e3fe625))
* **npm:** soak package releases for seven days before resolving them ([#2246](https://github.com/MustardSeedNetworks/seed/issues/2246)) ([6232407](https://github.com/MustardSeedNetworks/seed/commit/6232407aee696223cd9cbed295eea670718d958c))

## [0.213.40](https://github.com/MustardSeedNetworks/seed/compare/v0.213.39...v0.213.40) (2026-08-29)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.102.5 ([#2216](https://github.com/MustardSeedNetworks/seed/issues/2216)) ([c9adcef](https://github.com/MustardSeedNetworks/seed/commit/c9adcef5515da2d323b0cc897953c37c957aa4e2))

## [0.213.39](https://github.com/MustardSeedNetworks/seed/compare/v0.213.38...v0.213.39) (2026-08-29)


### Bug Fixes

* **auth:** give every minted token a unique id ([#2215](https://github.com/MustardSeedNetworks/seed/issues/2215)) ([7b03248](https://github.com/MustardSeedNetworks/seed/commit/7b0324861b86543120d479cb082df8213d2b26b3)), closes [#2214](https://github.com/MustardSeedNetworks/seed/issues/2214)


### Continuous Integration

* adopt the flake budget now the auth flake's cause is fixed ([#2194](https://github.com/MustardSeedNetworks/seed/issues/2194)) ([f8d4c7f](https://github.com/MustardSeedNetworks/seed/commit/f8d4c7f5211169366771dd9f41aeecf9ad79c512))

## [0.213.38](https://github.com/MustardSeedNetworks/seed/compare/v0.213.37...v0.213.38) (2026-08-29)


### Bug Fixes

* **auth:** do not let a stale 401 expire the session that replaced it ([#2208](https://github.com/MustardSeedNetworks/seed/issues/2208)) ([9a2ef06](https://github.com/MustardSeedNetworks/seed/commit/9a2ef067fe0f0572534a5efd8541b7fa29a29833)), closes [#2204](https://github.com/MustardSeedNetworks/seed/issues/2204)


### Continuous Integration

* drop the Codecov upload, keep the local coverage gate ([#2207](https://github.com/MustardSeedNetworks/seed/issues/2207)) ([6639e19](https://github.com/MustardSeedNetworks/seed/commit/6639e19ff4eb84c765b8abd6d5d3a6177d137f3a)), closes [#2206](https://github.com/MustardSeedNetworks/seed/issues/2206)

### Also shipped in this release

<!-- Added by scripts/check-release-changelog.py: these commits are
     contained in the tag but were absent from the generated
     changelog, because they merged after release-please last
     regenerated the release PR. -->

* fail the nightly SNMP suite when it tests nothing ([#2211](https://github.com/MustardSeedNetworks/seed/issues/2211)) ([a195d4dd](https://github.com/MustardSeedNetworks/seed/commit/a195d4dde8b900765e6503abc5ff2a89bbab70c4)) — _Continuous Integration_

## [0.213.37](https://github.com/MustardSeedNetworks/seed/compare/v0.213.36...v0.213.37) (2026-08-28)


### Bug Fixes

* **ui:** guard the vulnerabilities dereference in the details modal ([#2202](https://github.com/MustardSeedNetworks/seed/issues/2202)) ([6c735c2](https://github.com/MustardSeedNetworks/seed/commit/6c735c2a8aaf01897b952b9501bc3d2ec5568da2)), closes [#2201](https://github.com/MustardSeedNetworks/seed/issues/2201)

## [0.213.36](https://github.com/MustardSeedNetworks/seed/compare/v0.213.35...v0.213.36) (2026-08-28)


### Tests

* assert the no-discovery contract instead of skipping it ([#2196](https://github.com/MustardSeedNetworks/seed/issues/2196)) ([8133a92](https://github.com/MustardSeedNetworks/seed/commit/8133a9278d0ac53c8cda00da0d5fdb7c64755612)), closes [#2195](https://github.com/MustardSeedNetworks/seed/issues/2195)


### Continuous Integration

* actually evaluate the frontend coverage thresholds ([#2198](https://github.com/MustardSeedNetworks/seed/issues/2198)) ([76545b0](https://github.com/MustardSeedNetworks/seed/commit/76545b08c2003ea6dd7dd574cac215edf1ca3c3b)), closes [#2197](https://github.com/MustardSeedNetworks/seed/issues/2197)

## [0.213.35](https://github.com/MustardSeedNetworks/seed/compare/v0.213.34...v0.213.35) (2026-08-28)


### Continuous Integration

* fail loudly when a SARIF upload fails ([#2187](https://github.com/MustardSeedNetworks/seed/issues/2187)) ([2edef64](https://github.com/MustardSeedNetworks/seed/commit/2edef64cd678bdf8891f184de1906b113d8b75bb)), closes [#2186](https://github.com/MustardSeedNetworks/seed/issues/2186)


### Miscellaneous

* **deps:** lock file maintenance ([#2188](https://github.com/MustardSeedNetworks/seed/issues/2188)) ([61fbc80](https://github.com/MustardSeedNetworks/seed/commit/61fbc800700e4e8c9afaa384e532617561629148))
* **deps:** lock file maintenance ([#2191](https://github.com/MustardSeedNetworks/seed/issues/2191)) ([4341e66](https://github.com/MustardSeedNetworks/seed/commit/4341e66f60e3b4ab040722a6aadbcade0e93c659))
* **deps:** lock file maintenance ([#2192](https://github.com/MustardSeedNetworks/seed/issues/2192)) ([de09116](https://github.com/MustardSeedNetworks/seed/commit/de09116cd9fd9f27d99375e936334b3eba6bf41f))
* **deps:** update dependency js-yaml to v5.4.0 ([#2190](https://github.com/MustardSeedNetworks/seed/issues/2190)) ([efa7e8f](https://github.com/MustardSeedNetworks/seed/commit/efa7e8f5dc9ed5a53fb8488fac9a6f0630d947d6))

## [0.213.34](https://github.com/MustardSeedNetworks/seed/compare/v0.213.33...v0.213.34) (2026-08-28)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.102.3 ([#2171](https://github.com/MustardSeedNetworks/seed/issues/2171)) ([e429fa4](https://github.com/MustardSeedNetworks/seed/commit/e429fa4b9c065b1b556386d2430c7840017cfada))


### Continuous Integration

* compile and test Windows, and delete the dead NDP scaffolding it found ([#2176](https://github.com/MustardSeedNetworks/seed/issues/2176)) ([9c6e724](https://github.com/MustardSeedNetworks/seed/commit/9c6e72464f624eeb16202583cc63bee004afcbbb)), closes [#2175](https://github.com/MustardSeedNetworks/seed/issues/2175)
* use the App Client ID instead of the deprecated app-id input ([#2181](https://github.com/MustardSeedNetworks/seed/issues/2181)) ([4949c6f](https://github.com/MustardSeedNetworks/seed/commit/4949c6f9c971b29f82d0e6b958ca9b567d1a4d44))


### Miscellaneous

* **deps:** lock file maintenance ([#2173](https://github.com/MustardSeedNetworks/seed/issues/2173)) ([27f9af8](https://github.com/MustardSeedNetworks/seed/commit/27f9af84ec7638a8a501ce41f2a1883b1d0abe34))
* **deps:** lock file maintenance ([#2182](https://github.com/MustardSeedNetworks/seed/issues/2182)) ([8691f55](https://github.com/MustardSeedNetworks/seed/commit/8691f5538e75e419236798af68a0831f6bb42c1e))
* **deps:** lock file maintenance ([#2183](https://github.com/MustardSeedNetworks/seed/issues/2183)) ([f4e7214](https://github.com/MustardSeedNetworks/seed/commit/f4e72148281db437c64453c8f3e30ede264c4fb6))
* **deps:** update dependency @types/node to v26.3.0 ([#2172](https://github.com/MustardSeedNetworks/seed/issues/2172)) ([be93d4b](https://github.com/MustardSeedNetworks/seed/commit/be93d4baffcd4e5d30e6e33aa6b01235076cdfa3))
* **deps:** update github actions ([#2180](https://github.com/MustardSeedNetworks/seed/issues/2180)) ([7c8c954](https://github.com/MustardSeedNetworks/seed/commit/7c8c95463e0f3d832a8a9ae6caa1ecb96891d766))
* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.13.2 ([#2177](https://github.com/MustardSeedNetworks/seed/issues/2177)) ([144eac5](https://github.com/MustardSeedNetworks/seed/commit/144eac5a0f6ab83291247cc76114f55ab65a1b5e))

## [0.213.33](https://github.com/MustardSeedNetworks/seed/compare/v0.213.32...v0.213.33) (2026-08-27)


### Continuous Integration

* adopt shared-workflow v1.8.0 ([#2163](https://github.com/MustardSeedNetworks/seed/issues/2163)) ([1ee66df](https://github.com/MustardSeedNetworks/seed/commit/1ee66df4260a44e599c7af77983d6860c2ef7892))
* fix the dead-code counter, drop an ineffective cache, stop passing on no tests ([#2169](https://github.com/MustardSeedNetworks/seed/issues/2169)) ([c8646a8](https://github.com/MustardSeedNetworks/seed/commit/c8646a81e0566b8d910b44471c11081b754ccd79))
* make .nvmrc the only source for the Node version ([#2165](https://github.com/MustardSeedNetworks/seed/issues/2165)) ([7da1f45](https://github.com/MustardSeedNetworks/seed/commit/7da1f456117a258b9cb2bd3edc79ed08a1dc0aaa))
* make gate implementations trigger the gates they implement ([#2160](https://github.com/MustardSeedNetworks/seed/issues/2160)) ([ca29d0a](https://github.com/MustardSeedNetworks/seed/commit/ca29d0a1096c0b7847dca32f4d523ff8b29eb595))
* refuse to release a tag whose commit never passed CI ([#2167](https://github.com/MustardSeedNetworks/seed/issues/2167)) ([5dd8be5](https://github.com/MustardSeedNetworks/seed/commit/5dd8be5ffc0e2cf9e904a71aef80d477b98047a7))

## [0.213.32](https://github.com/MustardSeedNetworks/seed/compare/v0.213.31...v0.213.32) (2026-08-27)


### Features

* **reports:** expose the reporting service over the API ([#2156](https://github.com/MustardSeedNetworks/seed/issues/2156)) ([7ddba61](https://github.com/MustardSeedNetworks/seed/commit/7ddba617c0c72d2e29bff3fbaa48a9b0351ea8a8))
* **reports:** make the Reports page actually list and manage reports ([#2157](https://github.com/MustardSeedNetworks/seed/issues/2157)) ([3ff4f9d](https://github.com/MustardSeedNetworks/seed/commit/3ff4f9dbbab342270849666aa85631604998cbce)), closes [#2154](https://github.com/MustardSeedNetworks/seed/issues/2154)


### Bug Fixes

* **deps:** update module github.com/go-webauthn/webauthn to v0.18.0 ([#2152](https://github.com/MustardSeedNetworks/seed/issues/2152)) ([a64bb45](https://github.com/MustardSeedNetworks/seed/commit/a64bb458434fa647976aff4eb35b97423a321fcd))
* **reporting:** parse created_at instead of scanning a string into time.Time ([#2149](https://github.com/MustardSeedNetworks/seed/issues/2149)) ([35c946f](https://github.com/MustardSeedNetworks/seed/commit/35c946fe4e6692fb3be18a44af1e42ec49a39510)), closes [#2148](https://github.com/MustardSeedNetworks/seed/issues/2148) [#1261](https://github.com/MustardSeedNetworks/seed/issues/1261)
* **reporting:** query columns that exist, and stop dropping rows in silence ([#2153](https://github.com/MustardSeedNetworks/seed/issues/2153)) ([7df918b](https://github.com/MustardSeedNetworks/seed/commit/7df918b7a5d95dc5e016af426e318bcd40cf2e40)), closes [#2151](https://github.com/MustardSeedNetworks/seed/issues/2151)


### Tests

* **discovery:** pin the decoder-to-UI seam, and fix the blank description it exposed ([#2147](https://github.com/MustardSeedNetworks/seed/issues/2147)) ([b0fd38f](https://github.com/MustardSeedNetworks/seed/commit/b0fd38f3daee29db02429f3084ee2ec06edd14ee)), closes [#486](https://github.com/MustardSeedNetworks/seed/issues/486)


### Miscellaneous

* **deps:** lock file maintenance ([#2158](https://github.com/MustardSeedNetworks/seed/issues/2158)) ([79294fd](https://github.com/MustardSeedNetworks/seed/commit/79294fd5daef15c73a41d532b198b80f1e27b02f))
* **deps:** update actions/upload-artifact action to v7 ([#2131](https://github.com/MustardSeedNetworks/seed/issues/2131)) ([d011bef](https://github.com/MustardSeedNetworks/seed/commit/d011befa6778ae2cf40f524c13460e2d5c17ed46))

## [0.213.31](https://github.com/MustardSeedNetworks/seed/compare/v0.213.30...v0.213.31) (2026-08-27)


### Features

* **api:** device-credential vault CRUD endpoints ([#2116](https://github.com/MustardSeedNetworks/seed/issues/2116)) ([3d30ced](https://github.com/MustardSeedNetworks/seed/commit/3d30ced388c8312661dbcbca2f0c0f26328c4db7))
* **api:** gate the port scanner, and add the insecure-ports preset ([#2134](https://github.com/MustardSeedNetworks/seed/issues/2134)) ([9eb7d4b](https://github.com/MustardSeedNetworks/seed/commit/9eb7d4b42bc4c9b15d081e6945b64c183a0eba95))
* **ci:** run the fifty benchmarks, and gate on allocations rather than time ([#2125](https://github.com/MustardSeedNetworks/seed/issues/2125)) ([f8fb441](https://github.com/MustardSeedNetworks/seed/commit/f8fb441d4aa3ffbe3538ff9b2a57c0cfcda6e8fc))
* **credentials:** device-credential CRUD use-case with write-only secrets ([#2114](https://github.com/MustardSeedNetworks/seed/issues/2114)) ([c873968](https://github.com/MustardSeedNetworks/seed/commit/c8739687eeab6ed9224883c6463ea85321389023))
* **database:** list a client's device credentials ([#2113](https://github.com/MustardSeedNetworks/seed/issues/2113)) ([ee7a33f](https://github.com/MustardSeedNetworks/seed/commit/ee7a33f602ab3eb63dc669a36de058e5afc6aa96))
* **dhcp:** expose the DHCP lease, and stop grading it on a stopwatch ([#2137](https://github.com/MustardSeedNetworks/seed/issues/2137)) ([4cead74](https://github.com/MustardSeedNetworks/seed/commit/4cead743e655ebc4e22c119e23bdc9ec94a7fa26))


### Bug Fixes

* **ci:** restore the reachability baseline, which merged empty ([#2144](https://github.com/MustardSeedNetworks/seed/issues/2144)) ([45f159e](https://github.com/MustardSeedNetworks/seed/commit/45f159e1e88f69ff68c5c5d6edbeba5991aa8e07))
* **deps:** update dependency @tanstack/react-query to v5.102.1 ([#2120](https://github.com/MustardSeedNetworks/seed/issues/2120)) ([a260166](https://github.com/MustardSeedNetworks/seed/commit/a26016649920e8440697245d43be23cc0ff5001c))
* **deps:** update dependency @tanstack/react-query to v5.102.2 ([#2129](https://github.com/MustardSeedNetworks/seed/issues/2129)) ([65293fb](https://github.com/MustardSeedNetworks/seed/commit/65293fb55348d79d018f7eb174edcec832ffe031))
* **enumerate:** classify HID as a peripheral, and compute distance correctly ([#2133](https://github.com/MustardSeedNetworks/seed/issues/2133)) ([8599a35](https://github.com/MustardSeedNetworks/seed/commit/8599a35080ce03922013257ae54b7c52b0e814c3))
* **netif:** accept every netmask form, and roll back a partial apply ([#2132](https://github.com/MustardSeedNetworks/seed/issues/2132)) ([14a1323](https://github.com/MustardSeedNetworks/seed/commit/14a13231080ffd081954ba38bb26e065069d6e17))
* **system:** make the health caches real, so /api/system/health stops leaking threads ([#2123](https://github.com/MustardSeedNetworks/seed/issues/2123)) ([021c56f](https://github.com/MustardSeedNetworks/seed/commit/021c56f3487b4127f6dfb802a7792c330ff0ec89))
* **vuln:** extract versions programmatically instead of per-vendor regexes ([#2128](https://github.com/MustardSeedNetworks/seed/issues/2128)) ([23a354c](https://github.com/MustardSeedNetworks/seed/commit/23a354c620353a8c2b2acde71027a26fb55c351d))


### Code Refactoring

* **reporting:** lift the statistical primitives, drop the package ([#2139](https://github.com/MustardSeedNetworks/seed/issues/2139)) ([2aede4d](https://github.com/MustardSeedNetworks/seed/commit/2aede4d7132fe99e3e873eb9c9c394ed8c9e51d8))
* **snmp:** collapse fourteen copies of the credential sweep ([#2117](https://github.com/MustardSeedNetworks/seed/issues/2117)) ([a13fba0](https://github.com/MustardSeedNetworks/seed/commit/a13fba068aa5abe21af328a7639c2954738f7cc4))


### Tests

* **lldp:** cover the packet decoder, which had no tests at all ([#2143](https://github.com/MustardSeedNetworks/seed/issues/2143)) ([0d40508](https://github.com/MustardSeedNetworks/seed/commit/0d405082148689d06dfa31dd4ff9d64253898214))
* **logging:** pin that log values cannot forge a log entry ([#2122](https://github.com/MustardSeedNetworks/seed/issues/2122)) ([b45d96b](https://github.com/MustardSeedNetworks/seed/commit/b45d96b43d595a9c8fcc4f59ccb8bd010bde0163))
* **resolve:** cover the mDNS and NetBIOS wire paths ([#2127](https://github.com/MustardSeedNetworks/seed/issues/2127)) ([50ed277](https://github.com/MustardSeedNetworks/seed/commit/50ed277bd1ea3a3c9f82e258b1397b1248e4096f))
* **snmp:** exercise the client against a real net-snmp agent ([#2126](https://github.com/MustardSeedNetworks/seed/issues/2126)) ([939b9f5](https://github.com/MustardSeedNetworks/seed/commit/939b9f5bcfdc15436721ea778cb8586361f61607))
* **snmp:** replay recorded vendor walks through the collector chain ([#2130](https://github.com/MustardSeedNetworks/seed/issues/2130)) ([3f1c425](https://github.com/MustardSeedNetworks/seed/commit/3f1c425ec0c019dd5913ddbc3e0bd26d04c00009))


### Continuous Integration

* **dead-code:** make one step actually gate, on reachability ([#2135](https://github.com/MustardSeedNetworks/seed/issues/2135)) ([93f407a](https://github.com/MustardSeedNetworks/seed/commit/93f407aa2cf83d52775f1ecfa15b203c5e714515))
* drop -short from the race job ([#2142](https://github.com/MustardSeedNetworks/seed/issues/2142)) ([349cba1](https://github.com/MustardSeedNetworks/seed/commit/349cba1a089cf3f230e55a400be571c2d9461156))


### Miscellaneous

* **deps:** lock file maintenance ([#2121](https://github.com/MustardSeedNetworks/seed/issues/2121)) ([74c03cd](https://github.com/MustardSeedNetworks/seed/commit/74c03cd46323bbab96cf5799febc58b27b374997))
* **deps:** lock file maintenance ([#2145](https://github.com/MustardSeedNetworks/seed/issues/2145)) ([032c2a2](https://github.com/MustardSeedNetworks/seed/commit/032c2a205dfe758a126b970d8377cd8d64730b9d))
* **deps:** update dependency @types/react-dom to v19.2.5 ([#2140](https://github.com/MustardSeedNetworks/seed/issues/2140)) ([d670aa1](https://github.com/MustardSeedNetworks/seed/commit/d670aa108e0d89e154038ee39d03f052a2b059a2))
* **deps:** update node.js to v26.8.0 ([#2124](https://github.com/MustardSeedNetworks/seed/issues/2124)) ([6b5abbb](https://github.com/MustardSeedNetworks/seed/commit/6b5abbbc6fb270c7bf862b38c8e160c3bc759312))
* **deps:** update node.js to v26.8.1 ([#2141](https://github.com/MustardSeedNetworks/seed/issues/2141)) ([b8e6d16](https://github.com/MustardSeedNetworks/seed/commit/b8e6d168705c6a2683737a62558a641644cd2316))
* remove five superseded packages and three empty ones ([#2136](https://github.com/MustardSeedNetworks/seed/issues/2136)) ([a361e41](https://github.com/MustardSeedNetworks/seed/commit/a361e41afc54d02e7de055510832b45613843997))

## [0.213.30](https://github.com/MustardSeedNetworks/seed/compare/v0.213.29...v0.213.30) (2026-08-26)


### Bug Fixes

* **api:** detect an in-use port by the Winsock errno on Windows ([#2111](https://github.com/MustardSeedNetworks/seed/issues/2111)) ([37f594a](https://github.com/MustardSeedNetworks/seed/commit/37f594a147a3f0055507b47def65705d6861f031)), closes [#2096](https://github.com/MustardSeedNetworks/seed/issues/2096)

## [0.213.29](https://github.com/MustardSeedNetworks/seed/compare/v0.213.28...v0.213.29) (2026-08-26)


### Bug Fixes

* **ci:** ratchet the vitest coverage thresholds, and actually run them ([#2102](https://github.com/MustardSeedNetworks/seed/issues/2102)) ([40224aa](https://github.com/MustardSeedNetworks/seed/commit/40224aa5c9671bd4d869289851821ff055a902f8)), closes [#485](https://github.com/MustardSeedNetworks/seed/issues/485)
* **ci:** request the workflows scope for the release-please token ([#2107](https://github.com/MustardSeedNetworks/seed/issues/2107)) ([ed5a98d](https://github.com/MustardSeedNetworks/seed/commit/ed5a98d6f96d4597870687190938d9eb625d791d))
* **ci:** stop the TODO tracker reporting placeholders and piling up issues ([#2092](https://github.com/MustardSeedNetworks/seed/issues/2092)) ([5bbda36](https://github.com/MustardSeedNetworks/seed/commit/5bbda366e3fb6fd052610f456237b968533f2eeb)), closes [#2091](https://github.com/MustardSeedNetworks/seed/issues/2091)
* **config:** tighten the gateway ping and DNS default thresholds ([#2097](https://github.com/MustardSeedNetworks/seed/issues/2097)) ([b83b5a0](https://github.com/MustardSeedNetworks/seed/commit/b83b5a0a47587a4deccfbbf9d7d18cbcae74a114)), closes [#341](https://github.com/MustardSeedNetworks/seed/issues/341)
* **deps:** update dependency @tanstack/react-query to v5.102.0 ([#2105](https://github.com/MustardSeedNetworks/seed/issues/2105)) ([aa0d14a](https://github.com/MustardSeedNetworks/seed/commit/aa0d14a20646c203c83e9f23e12873b79d5d2551))
* **deps:** update module github.com/showwin/speedtest-go to v1.8.2 ([#2083](https://github.com/MustardSeedNetworks/seed/issues/2083)) ([f6761aa](https://github.com/MustardSeedNetworks/seed/commit/f6761aaf014637657d089dbae5b5ebbaf02ab9bb))
* **i18n:** fail the key gate on any finding, and see &lt;Trans&gt; keys ([#2086](https://github.com/MustardSeedNetworks/seed/issues/2086)) ([091e6ef](https://github.com/MustardSeedNetworks/seed/commit/091e6eff776ebe5f8f08b9987a07514ff5033475)), closes [#2085](https://github.com/MustardSeedNetworks/seed/issues/2085)
* **test:** stop the axe helper silently skipping rules it cannot evaluate ([#2098](https://github.com/MustardSeedNetworks/seed/issues/2098)) ([611607d](https://github.com/MustardSeedNetworks/seed/commit/611607d74afc6b6a2daeeb87e6d9b3cad1e73c03)), closes [#2051](https://github.com/MustardSeedNetworks/seed/issues/2051)
* **ts:** typecheck the test files, and fix the 39 errors that surfaced ([#2094](https://github.com/MustardSeedNetworks/seed/issues/2094)) ([da02764](https://github.com/MustardSeedNetworks/seed/commit/da027647ebdc3f7295fd2222d559e8f6c4c4f14d)), closes [#1946](https://github.com/MustardSeedNetworks/seed/issues/1946)


### Tests

* **dhcp:** replay DHCP OFFER frames through the rogue detector ([#2103](https://github.com/MustardSeedNetworks/seed/issues/2103)) ([7d492e3](https://github.com/MustardSeedNetworks/seed/commit/7d492e3b9985682966b2b86630aa4da425aa016c)), closes [#498](https://github.com/MustardSeedNetworks/seed/issues/498)
* **discovery:** cover the socket-free half of the ICMP pinger ([#2101](https://github.com/MustardSeedNetworks/seed/issues/2101)) ([8244d55](https://github.com/MustardSeedNetworks/seed/commit/8244d5525e271150723f34b47bf86ca4ec2b955e)), closes [#211](https://github.com/MustardSeedNetworks/seed/issues/211)
* **i18n:** assert real locale copy on the two login-path surfaces ([#2100](https://github.com/MustardSeedNetworks/seed/issues/2100)) ([559a3ec](https://github.com/MustardSeedNetworks/seed/commit/559a3ec05c53bb1dae5b2bca3ae422016815f9ce))


### Miscellaneous

* **deps:** lock file maintenance ([#2090](https://github.com/MustardSeedNetworks/seed/issues/2090)) ([956dfb9](https://github.com/MustardSeedNetworks/seed/commit/956dfb98f11b72606ed66028bc5b5dba5e4d7f05))
* **deps:** lock file maintenance ([#2106](https://github.com/MustardSeedNetworks/seed/issues/2106)) ([4b6e15c](https://github.com/MustardSeedNetworks/seed/commit/4b6e15c48d53086bab8a37cef15c125ee7ebab92))
* **deps:** lock file maintenance ([#2108](https://github.com/MustardSeedNetworks/seed/issues/2108)) ([864ec71](https://github.com/MustardSeedNetworks/seed/commit/864ec719b0d02f0eda1de027856a4e34c19f97ec))
* **dhcp:** remove the phantom Ack timing field ([#2095](https://github.com/MustardSeedNetworks/seed/issues/2095)) ([25b3f73](https://github.com/MustardSeedNetworks/seed/commit/25b3f735048d5446173e7343ab52d4f71c35032e)), closes [#2052](https://github.com/MustardSeedNetworks/seed/issues/2052)
* **i18n:** adopt the shared gate from MustardSeedNetworks/.github ([#2088](https://github.com/MustardSeedNetworks/seed/issues/2088)) ([e7b1627](https://github.com/MustardSeedNetworks/seed/commit/e7b16279fba027dcc02bb08e4b55cdc9f5645fe0)), closes [#2073](https://github.com/MustardSeedNetworks/seed/issues/2073)

## [0.213.28](https://github.com/MustardSeedNetworks/seed/compare/v0.213.27...v0.213.28) (2026-08-25)


### Features

* **macos:** sign the daemon and add installer notarization ([#2084](https://github.com/MustardSeedNetworks/seed/issues/2084)) ([932c86e](https://github.com/MustardSeedNetworks/seed/commit/932c86ed0fe59b8a6c79cdee43fe3be60c456d35))

## [0.213.27](https://github.com/MustardSeedNetworks/seed/compare/v0.213.26...v0.213.27) (2026-08-25)


### Bug Fixes

* **i18n:** localize the last 48 hardcoded strings and make the check block ([#2079](https://github.com/MustardSeedNetworks/seed/issues/2079)) ([a3b1188](https://github.com/MustardSeedNetworks/seed/commit/a3b11889452de849a367b2b00407dba9981a3655))
* **vlan:** stop reporting success for VLAN work macOS never performs ([#2078](https://github.com/MustardSeedNetworks/seed/issues/2078)) ([620b43b](https://github.com/MustardSeedNetworks/seed/commit/620b43b25672e188163154181a02e815d1039f52))
* **wifi:** launch the helper through LaunchServices, not by path ([#2081](https://github.com/MustardSeedNetworks/seed/issues/2081)) ([90bdc37](https://github.com/MustardSeedNetworks/seed/commit/90bdc37ac9b3fb3a3fd096570b8c22e6d8953047))

## [0.213.26](https://github.com/MustardSeedNetworks/seed/compare/v0.213.25...v0.213.26) (2026-08-24)


### Features

* **macos:** add a reliable Location Services status check ([#2077](https://github.com/MustardSeedNetworks/seed/issues/2077)) ([e7badcd](https://github.com/MustardSeedNetworks/seed/commit/e7badcd80eeaa8e26682371870a216b9e67970fe))

## [0.213.25](https://github.com/MustardSeedNetworks/seed/compare/v0.213.24...v0.213.25) (2026-08-24)


### Bug Fixes

* **i18n:** drop --ratchet and fix everything it was hiding ([#2067](https://github.com/MustardSeedNetworks/seed/issues/2067)) ([40922ea](https://github.com/MustardSeedNetworks/seed/commit/40922ea4d04e0e4fcf738060b381de267da3ea81))


### Miscellaneous

* **deps:** lock file maintenance ([#2068](https://github.com/MustardSeedNetworks/seed/issues/2068)) ([b3081b3](https://github.com/MustardSeedNetworks/seed/commit/b3081b3503734c637c6352bcee56b9b166d34569))

## [0.213.24](https://github.com/MustardSeedNetworks/seed/compare/v0.213.23...v0.213.24) (2026-08-24)


### Bug Fixes

* **deps:** update module github.com/mustardseednetworks/foundation to v0.5.0 ([#2057](https://github.com/MustardSeedNetworks/seed/issues/2057)) ([97a793e](https://github.com/MustardSeedNetworks/seed/commit/97a793e972b4420fcb6ba02c4979d92858c27d48))


### Miscellaneous

* **deps:** update dependency @biomejs/biome to v2.5.10 ([#2064](https://github.com/MustardSeedNetworks/seed/issues/2064)) ([7e87dd1](https://github.com/MustardSeedNetworks/seed/commit/7e87dd1c94b492c336babcf800f3c71fc91b3b3b))

## [0.213.23](https://github.com/MustardSeedNetworks/seed/compare/v0.213.22...v0.213.23) (2026-08-24)


### Features

* **wifi:** replace darwin airport and networksetup with CoreWLAN ([#2056](https://github.com/MustardSeedNetworks/seed/issues/2056)) ([e0a4a05](https://github.com/MustardSeedNetworks/seed/commit/e0a4a05c761630a5f4303640c415d47ac702e2b1))


### Miscellaneous

* **deps:** lock file maintenance ([#2054](https://github.com/MustardSeedNetworks/seed/issues/2054)) ([4f53ba3](https://github.com/MustardSeedNetworks/seed/commit/4f53ba3132756fa954ba0e9a2e1195cbd55363a6))

## [0.213.22](https://github.com/MustardSeedNetworks/seed/compare/v0.213.21...v0.213.22) (2026-08-24)


### Miscellaneous

* **settings:** document theme as a client-only preference, drop dead STORAGE_KEYS ([#2053](https://github.com/MustardSeedNetworks/seed/issues/2053)) ([fb9448c](https://github.com/MustardSeedNetworks/seed/commit/fb9448c5090932eea14cb057dda17773bacc4604))

## [0.213.21](https://github.com/MustardSeedNetworks/seed/compare/v0.213.20...v0.213.21) (2026-08-24)


### Miscellaneous

* **deps:** lock file maintenance ([#2048](https://github.com/MustardSeedNetworks/seed/issues/2048)) ([cd53f22](https://github.com/MustardSeedNetworks/seed/commit/cd53f226200d99a8fea781c46f83599315bf6108))

## [0.213.20](https://github.com/MustardSeedNetworks/seed/compare/v0.213.19...v0.213.20) (2026-08-24)


### Miscellaneous

* **deps:** lock file maintenance ([#2044](https://github.com/MustardSeedNetworks/seed/issues/2044)) ([1af879a](https://github.com/MustardSeedNetworks/seed/commit/1af879aa8df9773c8d15fa05293e128a744725ee))

## [0.213.19](https://github.com/MustardSeedNetworks/seed/compare/v0.213.18...v0.213.19) (2026-08-24)


### Bug Fixes

* **deps:** update module github.com/showwin/speedtest-go to v1.8.1 ([#2043](https://github.com/MustardSeedNetworks/seed/issues/2043)) ([d55c988](https://github.com/MustardSeedNetworks/seed/commit/d55c988e7945462a948184a966b7183867c996c7))

## [0.213.18](https://github.com/MustardSeedNetworks/seed/compare/v0.213.17...v0.213.18) (2026-08-23)


### Miscellaneous

* **deps:** move to Go 1.27.0 ([#2041](https://github.com/MustardSeedNetworks/seed/issues/2041)) ([175005d](https://github.com/MustardSeedNetworks/seed/commit/175005d20455fc288085d52df3f7fa4f30874129))

## [0.213.17](https://github.com/MustardSeedNetworks/seed/compare/v0.213.16...v0.213.17) (2026-08-23)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.0.12 ([#2038](https://github.com/MustardSeedNetworks/seed/issues/2038)) ([8431d7b](https://github.com/MustardSeedNetworks/seed/commit/8431d7b7bb7d8ec4dcc251d59472d8229703f608))


### Miscellaneous

* **deps:** lock file maintenance ([#2040](https://github.com/MustardSeedNetworks/seed/issues/2040)) ([90714bb](https://github.com/MustardSeedNetworks/seed/commit/90714bbce76be286a86e09148590ad347393e161))
* **deps:** update dependency @vitejs/plugin-react to v6.1.0 ([#2034](https://github.com/MustardSeedNetworks/seed/issues/2034)) ([a321e5e](https://github.com/MustardSeedNetworks/seed/commit/a321e5e6c0a5e6bde21ca0f525e657049d536b90))
* **deps:** update storybook monorepo to v10.5.10 ([#2037](https://github.com/MustardSeedNetworks/seed/issues/2037)) ([d924bc5](https://github.com/MustardSeedNetworks/seed/commit/d924bc5c3bfc13ee8cdb8115427ee5d649e1bcf8))

## [0.213.16](https://github.com/MustardSeedNetworks/seed/compare/v0.213.15...v0.213.16) (2026-08-23)


### Miscellaneous

* **deps:** update dependency vite to v8.2.2 ([#2033](https://github.com/MustardSeedNetworks/seed/issues/2033)) ([631af76](https://github.com/MustardSeedNetworks/seed/commit/631af7610ca85d3fd48804c6bd486f7a5fa3daf6))

## [0.213.15](https://github.com/MustardSeedNetworks/seed/compare/v0.213.14...v0.213.15) (2026-08-23)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.33.0 ([#2027](https://github.com/MustardSeedNetworks/seed/issues/2027)) ([bec6850](https://github.com/MustardSeedNetworks/seed/commit/bec6850b6004dbff83dced04b465ab03c79f29f8))

## [0.213.14](https://github.com/MustardSeedNetworks/seed/compare/v0.213.13...v0.213.14) (2026-08-22)


### Miscellaneous

* **deps:** lock file maintenance ([#2028](https://github.com/MustardSeedNetworks/seed/issues/2028)) ([53ea624](https://github.com/MustardSeedNetworks/seed/commit/53ea624cf362dd94208e40bc735a88ef71e09abc))
* **deps:** lock file maintenance ([#2030](https://github.com/MustardSeedNetworks/seed/issues/2030)) ([cefba60](https://github.com/MustardSeedNetworks/seed/commit/cefba605b8a56d34de99e28ef71886cc6ccc584f))

## [0.213.13](https://github.com/MustardSeedNetworks/seed/compare/v0.213.12...v0.213.13) (2026-08-22)


### Bug Fixes

* **deps:** update dependency immer to v11.1.18 ([#2024](https://github.com/MustardSeedNetworks/seed/issues/2024)) ([3053d6a](https://github.com/MustardSeedNetworks/seed/commit/3053d6a1ccdac8f2c6939cfbe3ca7f0fcdfddb8b))


### Continuous Integration

* serialise Release Please so concurrent runs stop racing the ref ([#2025](https://github.com/MustardSeedNetworks/seed/issues/2025)) ([c909bed](https://github.com/MustardSeedNetworks/seed/commit/c909bed625f35ce0bf23a973916b3c456f631528))

## [0.213.12](https://github.com/MustardSeedNetworks/seed/compare/v0.213.11...v0.213.12) (2026-08-22)


### Bug Fixes

* **deps:** update dependency react-hook-form to v7.86.0 ([#2018](https://github.com/MustardSeedNetworks/seed/issues/2018)) ([49794a6](https://github.com/MustardSeedNetworks/seed/commit/49794a6ab11445d2d300095b74492d447ee54c27))

## [0.213.11](https://github.com/MustardSeedNetworks/seed/compare/v0.213.10...v0.213.11) (2026-08-22)


### Bug Fixes

* **deps:** update dependency i18next to v26.4.0 ([#1841](https://github.com/MustardSeedNetworks/seed/issues/1841)) ([318f27e](https://github.com/MustardSeedNetworks/seed/commit/318f27e3600008b3e4c7095bee43a04cd22ea93f))
* **deps:** update dependency immer to v11.1.18 ([#2016](https://github.com/MustardSeedNetworks/seed/issues/2016)) ([33b6637](https://github.com/MustardSeedNetworks/seed/commit/33b66370d9c7cc883749d8d848050de585d6200f))
* **deps:** update dependency lucide-react to v1.33.0 ([#2017](https://github.com/MustardSeedNetworks/seed/issues/2017)) ([b638a03](https://github.com/MustardSeedNetworks/seed/commit/b638a03ed619ce8a5ef19b544e15c64f501878f0))
* **deps:** update dependency react-i18next to v17.0.12 ([#1843](https://github.com/MustardSeedNetworks/seed/issues/1843)) ([e9cbb33](https://github.com/MustardSeedNetworks/seed/commit/e9cbb33d6507589ccdf72a6d7f24ba4d51648027))


### Miscellaneous

* **deps:** lock file maintenance ([#2019](https://github.com/MustardSeedNetworks/seed/issues/2019)) ([738ff0c](https://github.com/MustardSeedNetworks/seed/commit/738ff0ce1f85ee48e0aa2a371bf687e64c1ae6a3))
* **deps:** update dependency @biomejs/biome to v2.5.10 ([#2013](https://github.com/MustardSeedNetworks/seed/issues/2013)) ([1c02bba](https://github.com/MustardSeedNetworks/seed/commit/1c02bbad925593890fd12cfa56cd71ef5b27e15c))
* **deps:** update dependency @vitejs/plugin-react to v6.1.0 ([#1838](https://github.com/MustardSeedNetworks/seed/issues/1838)) ([6ab2e29](https://github.com/MustardSeedNetworks/seed/commit/6ab2e29db7c36fee34126605a31cbebdd4fc56e9))
* **deps:** update frontend toolchain ([#2014](https://github.com/MustardSeedNetworks/seed/issues/2014)) ([ed89fbe](https://github.com/MustardSeedNetworks/seed/commit/ed89fbeeac87a5caeabf7315d7157c6185f984c6))
* **deps:** update storybook monorepo to v10.5.10 ([#2015](https://github.com/MustardSeedNetworks/seed/issues/2015)) ([fcff300](https://github.com/MustardSeedNetworks/seed/commit/fcff300aa7ff8355a9db3e60821f9a89770818cf))

## [0.213.10](https://github.com/MustardSeedNetworks/seed/compare/v0.213.9...v0.213.10) (2026-08-22)


### Bug Fixes

* **deps:** let npm regenerate the lockfile, which unblocks Renovate ([#2011](https://github.com/MustardSeedNetworks/seed/issues/2011)) ([8665e36](https://github.com/MustardSeedNetworks/seed/commit/8665e36bbd7db3853ef6e385a105c9c7d871354c))

## [0.213.9](https://github.com/MustardSeedNetworks/seed/compare/v0.213.8...v0.213.9) (2026-08-22)


### Continuous Integration

* exempt bots from the issue-title lint ([#2008](https://github.com/MustardSeedNetworks/seed/issues/2008)) ([c82f58d](https://github.com/MustardSeedNetworks/seed/commit/c82f58d102d16ced6206e995c2b2293d06e53c31))


### Miscellaneous

* **deps:** update dependency @biomejs/biome to v2.5.9 ([#2009](https://github.com/MustardSeedNetworks/seed/issues/2009)) ([9424489](https://github.com/MustardSeedNetworks/seed/commit/9424489b231951749913444b8115fb58cda6da16))

## [0.213.8](https://github.com/MustardSeedNetworks/seed/compare/v0.213.7...v0.213.8) (2026-08-21)


### Miscellaneous

* **deps:** sweep the frontend dependencies in one change ([#2005](https://github.com/MustardSeedNetworks/seed/issues/2005)) ([191b5bb](https://github.com/MustardSeedNetworks/seed/commit/191b5bb0521c4b1fa8ac343e09f70b519efa165c))

## [0.213.7](https://github.com/MustardSeedNetworks/seed/compare/v0.213.6...v0.213.7) (2026-08-21)


### Bug Fixes

* **deps:** update dependency @hookform/resolvers to v5.9.1 ([#1987](https://github.com/MustardSeedNetworks/seed/issues/1987)) ([f00df75](https://github.com/MustardSeedNetworks/seed/commit/f00df75e328e1a7720880cf0a4ceaa26fd84e340))
* **deps:** update dependency immer to v11.1.17 ([#1965](https://github.com/MustardSeedNetworks/seed/issues/1965)) ([4588564](https://github.com/MustardSeedNetworks/seed/commit/4588564ab4647e06b1d0dc811b7b6ad9a286f935))
* **deps:** update dependency lucide-react to v1.32.0 ([#2000](https://github.com/MustardSeedNetworks/seed/issues/2000)) ([ee90789](https://github.com/MustardSeedNetworks/seed/commit/ee9078948d932f64f6838c67d0af3b91a0b46519))


### Miscellaneous

* **deps:** update module honnef.co/go/tools to v0.8.1 ([#2004](https://github.com/MustardSeedNetworks/seed/issues/2004)) ([74ae649](https://github.com/MustardSeedNetworks/seed/commit/74ae64946351544c903ec509a1be23d0121ce4f6))
* **deps:** update storybook monorepo to v10.5.9 ([#1855](https://github.com/MustardSeedNetworks/seed/issues/1855)) ([7e0a1b5](https://github.com/MustardSeedNetworks/seed/commit/7e0a1b5d291495969762f91fed9349302ba7a8e2))

## [0.213.6](https://github.com/MustardSeedNetworks/seed/compare/v0.213.5...v0.213.6) (2026-08-21)


### Code Refactoring

* **database:** canonicalize SNMP device credentials ([#1998](https://github.com/MustardSeedNetworks/seed/issues/1998)) ([ad11d26](https://github.com/MustardSeedNetworks/seed/commit/ad11d260ed5ab938b67c2390eafd4884e220c874))


### Continuous Integration

* refuse to start tests while orphaned test binaries are running ([#1997](https://github.com/MustardSeedNetworks/seed/issues/1997)) ([c39a7ae](https://github.com/MustardSeedNetworks/seed/commit/c39a7ae170c5ce01747b34568879803d46a5e076))

## [0.213.5](https://github.com/MustardSeedNetworks/seed/compare/v0.213.4...v0.213.5) (2026-08-21)


### Features

* **auth:** carry the session's owning client as an unforgeable claim ([#1992](https://github.com/MustardSeedNetworks/seed/issues/1992)) ([f14cf1c](https://github.com/MustardSeedNetworks/seed/commit/f14cf1c24808b4ce793ae42f6846928de3d1c80a)), closes [#1797](https://github.com/MustardSeedNetworks/seed/issues/1797)
* **build:** enable the React Compiler, keeping every existing memo ([#1993](https://github.com/MustardSeedNetworks/seed/issues/1993)) ([87cf357](https://github.com/MustardSeedNetworks/seed/commit/87cf3570622fbdc2bf32389e753837c20c91cdb7))


### Bug Fixes

* **test:** run the React Compiler in vitest, so tests exercise what ships ([#1995](https://github.com/MustardSeedNetworks/seed/issues/1995)) ([421beef](https://github.com/MustardSeedNetworks/seed/commit/421beeffd424a5ee7d999f26573a2b7b6f667bc4))


### Code Refactoring

* **polling:** separate scheduler and tenant-scoped management seams ([#1996](https://github.com/MustardSeedNetworks/seed/issues/1996)) ([1cf668c](https://github.com/MustardSeedNetworks/seed/commit/1cf668c91db314438502ef985e03c2757acbcbba))


### Miscellaneous

* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.13.1 ([#1989](https://github.com/MustardSeedNetworks/seed/issues/1989)) ([82080d1](https://github.com/MustardSeedNetworks/seed/commit/82080d1cb997e585cf40e42dfab74ca72441e2f1))
* **deps:** update module honnef.co/go/tools to v0.8.0 ([#1990](https://github.com/MustardSeedNetworks/seed/issues/1990)) ([ffea7e7](https://github.com/MustardSeedNetworks/seed/commit/ffea7e7e4091d9234d2df45155a11bbad14153bb))
* **ts:** adopt verbatimModuleSyntax and gate the fleet's strictness contract ([#1988](https://github.com/MustardSeedNetworks/seed/issues/1988)) ([6d2c696](https://github.com/MustardSeedNetworks/seed/commit/6d2c6965cbb9e635b0e8da74eb9ccc534a8265fa))

## [0.213.4](https://github.com/MustardSeedNetworks/seed/compare/v0.213.3...v0.213.4) (2026-08-20)


### Bug Fixes

* **deps:** bump golang.org/x/mod to v0.40.0 for CVE-2026-56864/56865 ([#1983](https://github.com/MustardSeedNetworks/seed/issues/1983)) ([5eb06cb](https://github.com/MustardSeedNetworks/seed/commit/5eb06cbf41787f4fec9abff0e1f9af76b8f7fc83)), closes [#1982](https://github.com/MustardSeedNetworks/seed/issues/1982)
* **lint:** scope Biome's dist, build and coverage excludes to where they land ([#1980](https://github.com/MustardSeedNetworks/seed/issues/1980)) ([36c309c](https://github.com/MustardSeedNetworks/seed/commit/36c309c9cf404dc94d883c3984d2d1e529fec5b4))
* **polling:** fail closed at the SNMP dialer, not just at the resolver ([#1977](https://github.com/MustardSeedNetworks/seed/issues/1977)) ([7fb42ab](https://github.com/MustardSeedNetworks/seed/commit/7fb42abd60b9d8ac0d691db315f650e1414c52b2)), closes [#1798](https://github.com/MustardSeedNetworks/seed/issues/1798)
* **test:** give the airspace fixture the BSSView field it claims to have ([#1985](https://github.com/MustardSeedNetworks/seed/issues/1985)) ([ca893a2](https://github.com/MustardSeedNetworks/seed/commit/ca893a2af04f27f7968b4f17c0f17cefa5a6900f)), closes [#1984](https://github.com/MustardSeedNetworks/seed/issues/1984)
* **ui:** let a whole-page absence fill the page instead of one grid cell ([#1978](https://github.com/MustardSeedNetworks/seed/issues/1978)) ([802dc3a](https://github.com/MustardSeedNetworks/seed/commit/802dc3aee73dda598fec8f6398b4e34c0e725175))

## [0.213.3](https://github.com/MustardSeedNetworks/seed/compare/v0.213.2...v0.213.3) (2026-08-20)


### Features

* **ui:** adopt the Card grid archetype and make card absence explain itself ([#1976](https://github.com/MustardSeedNetworks/seed/issues/1976)) ([95891d2](https://github.com/MustardSeedNetworks/seed/commit/95891d2ca9834133aced87c613ea1c7a705aab86))


### Bug Fixes

* **ci:** run the E2E jobs in Playwright's container image ([#1961](https://github.com/MustardSeedNetworks/seed/issues/1961)) ([bf22ddb](https://github.com/MustardSeedNetworks/seed/commit/bf22ddb8df79b587699547276ea42581aa4d0137))
* **deps:** update module github.com/stretchr/testify to v1.12.1 ([#1970](https://github.com/MustardSeedNetworks/seed/issues/1970)) ([b190b47](https://github.com/MustardSeedNetworks/seed/commit/b190b47adeee6c488380eb1efecf24f210dd7b0d))
* **deps:** update module modernc.org/sqlite to v1.57.0 ([#1967](https://github.com/MustardSeedNetworks/seed/issues/1967)) ([dd8f0d3](https://github.com/MustardSeedNetworks/seed/commit/dd8f0d32885ff8f0f25c58d9daebd9b2ce7eb228))
* **polling:** scope SNMP credential reads to the target's client ([#1971](https://github.com/MustardSeedNetworks/seed/issues/1971)) ([0ec99c2](https://github.com/MustardSeedNetworks/seed/commit/0ec99c2c29cc9867b6693975ccc7872c8ca56855))


### Code Refactoring

* **topology:** adopt the List + detail archetype ([#1973](https://github.com/MustardSeedNetworks/seed/issues/1973)) ([9017b27](https://github.com/MustardSeedNetworks/seed/commit/9017b2704187415b900ee4242dcdcfb8f6dfebd7))


### Tests

* **topology:** cover TopologyPage before the archetype refactor touches it ([#1960](https://github.com/MustardSeedNetworks/seed/issues/1960)) ([8c3ac62](https://github.com/MustardSeedNetworks/seed/commit/8c3ac620d1aa9fe699e16be946bf56e2530c6a28))


### Continuous Integration

* reconcile skipped releases with a 3-hourly release-please run ([#1959](https://github.com/MustardSeedNetworks/seed/issues/1959)) ([555a3e2](https://github.com/MustardSeedNetworks/seed/commit/555a3e2d2c1e2a6ab97332a0c8a15f30e05f5039))


### Miscellaneous

* **deps:** lock file maintenance ([#1963](https://github.com/MustardSeedNetworks/seed/issues/1963)) ([1ad5d08](https://github.com/MustardSeedNetworks/seed/commit/1ad5d0873c25f0b2515afbce6023bbec72c81ad2))
* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.13.0 ([#1975](https://github.com/MustardSeedNetworks/seed/issues/1975)) ([659d9c7](https://github.com/MustardSeedNetworks/seed/commit/659d9c71e26ab3735e739bcaf78d3c74a12b633f))

## [0.213.2](https://github.com/MustardSeedNetworks/seed/compare/v0.213.1...v0.213.2) (2026-08-18)


### Bug Fixes

* **ci:** replace the hand-rolled apt wrappers with the fleet composite ([#1958](https://github.com/MustardSeedNetworks/seed/issues/1958)) ([12568ec](https://github.com/MustardSeedNetworks/seed/commit/12568ec742d1d77e29460aa805f3ed654c565637))
* **ci:** wait out dpkg lock contention instead of retrying into it ([#1956](https://github.com/MustardSeedNetworks/seed/issues/1956)) ([4c7c429](https://github.com/MustardSeedNetworks/seed/commit/4c7c42956981ed38a6523fa6383194f1a83b33cc))


### Code Refactoring

* **ui:** delete the dead card type model and settle the status vocabulary ([#1953](https://github.com/MustardSeedNetworks/seed/issues/1953)) ([ba21e98](https://github.com/MustardSeedNetworks/seed/commit/ba21e98bbdea94e32dcbfa96602ca35322986bbe))

## [0.213.1](https://github.com/MustardSeedNetworks/seed/compare/v0.213.0...v0.213.1) (2026-08-18)


### Features

* **ui:** point the header's help at the drawer and add the List + detail archetype ([#1948](https://github.com/MustardSeedNetworks/seed/issues/1948)) ([650c779](https://github.com/MustardSeedNetworks/seed/commit/650c77908dcded91b5e536493a0c71d6fbe28554))

## [0.213.0](https://github.com/MustardSeedNetworks/seed/compare/v0.212.11...v0.213.0) (2026-08-17)


### ⚠ BREAKING CHANGES

* **wifi:** remove survey API runtime and survey_samples table ([#1934](https://github.com/MustardSeedNetworks/seed/issues/1934))

### Features

* **discovery:** record the VLAN each neighbour was heard on ([#1935](https://github.com/MustardSeedNetworks/seed/issues/1935)) ([c0042dd](https://github.com/MustardSeedNetworks/seed/commit/c0042dde587d4c3fdd3b5fb526612f541659c924)), closes [#1929](https://github.com/MustardSeedNetworks/seed/issues/1929)
* **polling:** resolve SNMP credentials and fail closed without them ([#1933](https://github.com/MustardSeedNetworks/seed/issues/1933)) ([26b0b09](https://github.com/MustardSeedNetworks/seed/commit/26b0b09c604de758c8becf7e75f52e42f90cb3c1))


### Bug Fixes

* **deps:** update module github.com/stretchr/testify to v1.12.0 ([#1926](https://github.com/MustardSeedNetworks/seed/issues/1926)) ([b343797](https://github.com/MustardSeedNetworks/seed/commit/b343797fd253c9faa42427a23e6403d83b441125))
* **discovery:** decode LLDP and CDP on 802.1Q trunks ([#1923](https://github.com/MustardSeedNetworks/seed/issues/1923)) ([49bbb09](https://github.com/MustardSeedNetworks/seed/commit/49bbb095484e669104e84fff15e4fca15ceea054)), closes [#1922](https://github.com/MustardSeedNetworks/seed/issues/1922)
* **discovery:** parse the real EDP header, not an invented one ([#1938](https://github.com/MustardSeedNetworks/seed/issues/1938)) ([68f08e2](https://github.com/MustardSeedNetworks/seed/commit/68f08e2a22b7db1ba8eed145dd2e517100cab060)), closes [#1937](https://github.com/MustardSeedNetworks/seed/issues/1937)


### Code Refactoring

* **wifi:** remove survey API runtime and survey_samples table ([#1934](https://github.com/MustardSeedNetworks/seed/issues/1934)) ([5736509](https://github.com/MustardSeedNetworks/seed/commit/573650946f8fac17cb63d8572df77c367461f6ce))


### Documentation

* drop Lighthouse from the CI job reference ([#1931](https://github.com/MustardSeedNetworks/seed/issues/1931)) ([ef1b346](https://github.com/MustardSeedNetworks/seed/commit/ef1b34684b9b56ddcae35341c57ef47b8ae7a152)), closes [#1911](https://github.com/MustardSeedNetworks/seed/issues/1911)


### Continuous Integration

* make CI conformance a blocking gate ([#1924](https://github.com/MustardSeedNetworks/seed/issues/1924)) ([a725441](https://github.com/MustardSeedNetworks/seed/commit/a725441450bdf9abe248f62b3d851e8a06ceb218))


### Miscellaneous

* **deps:** lock file maintenance ([#1919](https://github.com/MustardSeedNetworks/seed/issues/1919)) ([95e1b78](https://github.com/MustardSeedNetworks/seed/commit/95e1b780f428964b3d9d09d378a2232bd005cdce))
* remove dead SNMPCollector.CollectBatch and CollectorResult ([#1930](https://github.com/MustardSeedNetworks/seed/issues/1930)) ([c73087c](https://github.com/MustardSeedNetworks/seed/commit/c73087c5b736fc3f64acff6121e28f570970e57d))

## [0.212.11](https://github.com/MustardSeedNetworks/seed/compare/v0.212.10...v0.212.11) (2026-08-17)


### Tests

* **e2e:** drop duplicated smoke coverage and a test that could not fail ([#1913](https://github.com/MustardSeedNetworks/seed/issues/1913)) ([4f48ce4](https://github.com/MustardSeedNetworks/seed/commit/4f48ce4aa788623be1d95a05c7b93d2266c3c827))
* **storybook:** gate all passing stories instead of one synthetic story ([#1917](https://github.com/MustardSeedNetworks/seed/issues/1917)) ([a0d2daa](https://github.com/MustardSeedNetworks/seed/commit/a0d2daa11da18f36b24d1d2aea162f025adb1b57))


### Continuous Integration

* drop Lighthouse ([#1912](https://github.com/MustardSeedNetworks/seed/issues/1912)) ([bacf0b4](https://github.com/MustardSeedNetworks/seed/commit/bacf0b4cce493032cec14bb90a98dba428d2bdcf))


### Miscellaneous

* **deps:** update module github.com/google/go-licenses to v2 ([#1910](https://github.com/MustardSeedNetworks/seed/issues/1910)) ([4968dc5](https://github.com/MustardSeedNetworks/seed/commit/4968dc5eb9683a86d2a2144600eb0f462d01b4c6))

## [0.212.10](https://github.com/MustardSeedNetworks/seed/compare/v0.212.9...v0.212.10) (2026-08-16)


### Bug Fixes

* **ci:** give markdown lint a base ref in the merge queue ([#1901](https://github.com/MustardSeedNetworks/seed/issues/1901)) ([3c2d3e8](https://github.com/MustardSeedNetworks/seed/commit/3c2d3e8c2717b6345dceaa10aef7df1bd68f1b40))


### Miscellaneous

* un-fake the revive doc-comment gate and satisfy it ([#1905](https://github.com/MustardSeedNetworks/seed/issues/1905)) ([a6643c0](https://github.com/MustardSeedNetworks/seed/commit/a6643c02dfc779a79af91201ffc57fd02ce5d756))

## [0.212.9](https://github.com/MustardSeedNetworks/seed/compare/v0.212.8...v0.212.9) (2026-08-16)


### Continuous Integration

* make required checks report on merge_group ([#1898](https://github.com/MustardSeedNetworks/seed/issues/1898)) ([28bba41](https://github.com/MustardSeedNetworks/seed/commit/28bba41e4e2d932f0eb76d33c968800494db8112))
* stop PRs writing their own cache copies ([#1896](https://github.com/MustardSeedNetworks/seed/issues/1896)) ([021f6c1](https://github.com/MustardSeedNetworks/seed/commit/021f6c1c44bfee5b615c24a78a250b32f7b91dc4))

## [0.212.8](https://github.com/MustardSeedNetworks/seed/compare/v0.212.7...v0.212.8) (2026-08-16)


### Bug Fixes

* **release:** skip apt when the build toolchain is already present ([#1881](https://github.com/MustardSeedNetworks/seed/issues/1881)) ([8669da4](https://github.com/MustardSeedNetworks/seed/commit/8669da4db02fc9d6f79207808a4af40153f77fd9))

## [0.212.7](https://github.com/MustardSeedNetworks/seed/compare/v0.212.6...v0.212.7) (2026-08-16)


### Bug Fixes

* **lint:** align local golangci-lint with the version CI runs ([#1888](https://github.com/MustardSeedNetworks/seed/issues/1888)) ([9038f12](https://github.com/MustardSeedNetworks/seed/commit/9038f121dee107e943980a3916c86163b966ae0b))


### Continuous Integration

* declare Go tools in go.mod and drop redundant work ([#1883](https://github.com/MustardSeedNetworks/seed/issues/1883)) ([a81f855](https://github.com/MustardSeedNetworks/seed/commit/a81f855a1ed7179bf42cd7e77dadfaed19771acb))
* declare which jobs deliberately do not gate a merge ([#1893](https://github.com/MustardSeedNetworks/seed/issues/1893)) ([f6beb5f](https://github.com/MustardSeedNetworks/seed/commit/f6beb5fcf9dfb8102e44043cf72a509e64e0cde7))


### Miscellaneous

* **ci:** remove dependabot, Renovate covers the same ecosystems ([#1885](https://github.com/MustardSeedNetworks/seed/issues/1885)) ([9ab267e](https://github.com/MustardSeedNetworks/seed/commit/9ab267eee2a6e5671fe87aca96fda4c5517088f8))
* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.12.2 ([#1886](https://github.com/MustardSeedNetworks/seed/issues/1886)) ([f064427](https://github.com/MustardSeedNetworks/seed/commit/f064427e15ef621e5936cc9a104c173f55ccf94e))
* **release:** drop the no-op trigger-release job ([#1891](https://github.com/MustardSeedNetworks/seed/issues/1891)) ([173fee3](https://github.com/MustardSeedNetworks/seed/commit/173fee3a93b254aff16cf820551d9b2c6c3ca338))

## [0.212.6](https://github.com/MustardSeedNetworks/seed/compare/v0.212.5...v0.212.6) (2026-08-16)


### Bug Fixes

* **ci:** bound apt steps so a stalled mirror fails fast ([#1878](https://github.com/MustardSeedNetworks/seed/issues/1878)) ([1419165](https://github.com/MustardSeedNetworks/seed/commit/1419165ab00f0c7a80333282f0a60f9f1799d43e))
* **ci:** bound apt waits in Playwright OS-deps step ([#1876](https://github.com/MustardSeedNetworks/seed/issues/1876)) ([33546e5](https://github.com/MustardSeedNetworks/seed/commit/33546e580c1f4b42fee80a3e72513be50adf3941))

## [0.212.5](https://github.com/MustardSeedNetworks/seed/compare/v0.212.4...v0.212.5) (2026-08-15)


### Miscellaneous

* **deps:** take codeql-action to v4.37.7 ([#1873](https://github.com/MustardSeedNetworks/seed/issues/1873)) ([178f9e5](https://github.com/MustardSeedNetworks/seed/commit/178f9e557787618370c6e0d4c1a6b88be29c06f0))

## [0.212.4](https://github.com/MustardSeedNetworks/seed/compare/v0.212.3...v0.212.4) (2026-08-15)


### Bug Fixes

* **ci:** exempt bot PRs from the required PR-body check ([#1847](https://github.com/MustardSeedNetworks/seed/issues/1847)) ([f6e2b1e](https://github.com/MustardSeedNetworks/seed/commit/f6e2b1e570271662f7b89f8c28aaefaf8fc7a6cf))
* **deps:** update dependency immer to v11.1.16 ([#1842](https://github.com/MustardSeedNetworks/seed/issues/1842)) ([1121303](https://github.com/MustardSeedNetworks/seed/commit/1121303fe07852eb472871bb24043d0d3bcd1bf6))
* **deps:** update go dependencies ([#1845](https://github.com/MustardSeedNetworks/seed/issues/1845)) ([926e9ae](https://github.com/MustardSeedNetworks/seed/commit/926e9aee194bd20f08fcf7a2b23780f2ca5aac52))
* **release:** stop requesting an App permission that is not granted ([#1866](https://github.com/MustardSeedNetworks/seed/issues/1866)) ([5f01cbb](https://github.com/MustardSeedNetworks/seed/commit/5f01cbb5456f6048ff6655321d8cb9e910694a50))


### Continuous Integration

* cache Playwright browsers and refresh CI.md ([#1834](https://github.com/MustardSeedNetworks/seed/issues/1834)) ([adc54a5](https://github.com/MustardSeedNetworks/seed/commit/adc54a5dd0b75d9f21e75d442742f825724ffd45))
* pin Node via the setup-node composite everywhere ([#1836](https://github.com/MustardSeedNetworks/seed/issues/1836)) ([8b6ad41](https://github.com/MustardSeedNetworks/seed/commit/8b6ad41aba5502a9fcf62846ad7b48463cb80c75))
* scope workflow permissions to jobs and gate on zizmor ([#1833](https://github.com/MustardSeedNetworks/seed/issues/1833)) ([1d9abe3](https://github.com/MustardSeedNetworks/seed/commit/1d9abe343240bc5d3319e190f1ecdc6673b1dccb))


### Miscellaneous

* **deps:** lock file maintenance ([#1861](https://github.com/MustardSeedNetworks/seed/issues/1861)) ([07a09e0](https://github.com/MustardSeedNetworks/seed/commit/07a09e03876250205d941d64f5fe2e644948630d))
* **deps:** lock file maintenance ([#1869](https://github.com/MustardSeedNetworks/seed/issues/1869)) ([4fc7e3e](https://github.com/MustardSeedNetworks/seed/commit/4fc7e3e14eb28edf2013da793e1cb900e9fbdc3c))
* **deps:** take remaining dependencies to latest ([#1864](https://github.com/MustardSeedNetworks/seed/issues/1864)) ([4a99249](https://github.com/MustardSeedNetworks/seed/commit/4a99249e84f5b0c08607369012c5fb7feb73f007))
* **deps:** take the frontend toolchain to latest and adopt TypeScript 7 ([#1852](https://github.com/MustardSeedNetworks/seed/issues/1852)) ([2928ca2](https://github.com/MustardSeedNetworks/seed/commit/2928ca2326eef0edfd9747b2884c14ff1edcef26))
* **deps:** update commitlint monorepo ([#1846](https://github.com/MustardSeedNetworks/seed/issues/1846)) ([2620f7a](https://github.com/MustardSeedNetworks/seed/commit/2620f7a6a56625a9e266515f533ed0f6b3fe181e))
* **deps:** update dependency lint-staged to v17.3.0 ([#1853](https://github.com/MustardSeedNetworks/seed/issues/1853)) ([55a9083](https://github.com/MustardSeedNetworks/seed/commit/55a90837a2d33d40cf1d3899657d8133aad7bf82))

## [0.212.3](https://github.com/MustardSeedNetworks/seed/compare/v0.212.2...v0.212.3) (2026-08-15)


### Bug Fixes

* **release:** harden release supply chain ([#1827](https://github.com/MustardSeedNetworks/seed/issues/1827)) ([7e0f617](https://github.com/MustardSeedNetworks/seed/commit/7e0f617c703ecc37a9051598da18270ecee55284))


### Continuous Integration

* cut CI wall-clock and make inert gates enforce ([#1831](https://github.com/MustardSeedNetworks/seed/issues/1831)) ([28d817f](https://github.com/MustardSeedNetworks/seed/commit/28d817f0b90b5dac34bc3694e26c81849da69014))
* **lint:** enforce full-tree Go lint ([#1828](https://github.com/MustardSeedNetworks/seed/issues/1828)) ([d969f5f](https://github.com/MustardSeedNetworks/seed/commit/d969f5fe6f3706f774c3afdfbf0582244dad5a92))


### Miscellaneous

* **discovery:** refresh embedded IEEE OUI registry (20260814) ([#1829](https://github.com/MustardSeedNetworks/seed/issues/1829)) ([6fe719a](https://github.com/MustardSeedNetworks/seed/commit/6fe719a7a27962b98e4c5b80034959b1a6376fbb))

## [0.212.2](https://github.com/MustardSeedNetworks/seed/compare/v0.212.1...v0.212.2) (2026-08-14)


### Bug Fixes

* **release:** keep Syft outside checkout ([#1825](https://github.com/MustardSeedNetworks/seed/issues/1825)) ([b2d38de](https://github.com/MustardSeedNetworks/seed/commit/b2d38dedf8baa7faebeedb231432588dd9885174))

## [0.212.1](https://github.com/MustardSeedNetworks/seed/compare/v0.212.0...v0.212.1) (2026-08-14)


### Features

* **ui:** per-item module accent colour in the sidebar (M1 follow-up) ([#1682](https://github.com/MustardSeedNetworks/seed/issues/1682)) ([2aa1f1c](https://github.com/MustardSeedNetworks/seed/commit/2aa1f1c730fd9da38315f6417dff246eee0d9558))


### Bug Fixes

* **build:** honest quality gates — propagate exit codes, fix hidden lint/race findings ([#1723](https://github.com/MustardSeedNetworks/seed/issues/1723)) ([474fcaf](https://github.com/MustardSeedNetworks/seed/commit/474fcafc4a5d974981dd6392035db2f89e67dc65))
* **csrf:** gate CSRF session key on JWT structure ([#1757](https://github.com/MustardSeedNetworks/seed/issues/1757)) ([e1dbefe](https://github.com/MustardSeedNetworks/seed/commit/e1dbefe7a6c1114bdb2dc76e7d02a962a7f50a01))
* **database:** enforce foreign keys across pool ([#1787](https://github.com/MustardSeedNetworks/seed/issues/1787)) ([a90f5cf](https://github.com/MustardSeedNetworks/seed/commit/a90f5cf266e52e11543379e3b811ed22f771c8ce))
* **license:** remove vaporware features from the Pro catalog ([#1761](https://github.com/MustardSeedNetworks/seed/issues/1761)) ([f5533b1](https://github.com/MustardSeedNetworks/seed/commit/f5533b1443dfcaaaf3b3d2b94112704af6040056))
* **release:** run Syft installation under Bash ([#1803](https://github.com/MustardSeedNetworks/seed/issues/1803)) ([5dc0f5c](https://github.com/MustardSeedNetworks/seed/commit/5dc0f5c016fc278e04ad5351160073d3ab1501cb))
* **release:** synchronize Seed version metadata ([#1824](https://github.com/MustardSeedNetworks/seed/issues/1824)) ([9925f88](https://github.com/MustardSeedNetworks/seed/commit/9925f8804ee6b2e3edb262528b3d27e8b8fcb384))
* **security:** bump Go 1.26.5 and gate Trivy SARIF ([#1747](https://github.com/MustardSeedNetworks/seed/issues/1747)) ([77378ed](https://github.com/MustardSeedNetworks/seed/commit/77378ed496106a14aa0565d121afde790530dd68))
* **security:** bump Go to 1.26.6 for seven reachable stdlib CVEs ([#1822](https://github.com/MustardSeedNetworks/seed/issues/1822)) ([f6bfe65](https://github.com/MustardSeedNetworks/seed/commit/f6bfe654596bf81ffa72547b897a30e248f0eb64))
* **security:** resolve CodeQL alerts (allocation caps, TLS inspect, secure RNG) ([#1728](https://github.com/MustardSeedNetworks/seed/issues/1728)) ([2a39e22](https://github.com/MustardSeedNetworks/seed/commit/2a39e22a6ae93d6e00843689e9bd1cdd4d887092))
* **tls:** remove ACME and plaintext serving ([#1804](https://github.com/MustardSeedNetworks/seed/issues/1804)) ([4255ea1](https://github.com/MustardSeedNetworks/seed/commit/4255ea1fe7d324a4c6e4dcec10fe8aa5b4a48a33))
* **ui:** close SEED_UI_ARCH_PLAN D-batch — distinct brand green (L1) + profile entry points (VL1) + on-brand AA (VL2) ([#1680](https://github.com/MustardSeedNetworks/seed/issues/1680)) ([af1e7d1](https://github.com/MustardSeedNetworks/seed/commit/af1e7d1496b965f3c507df7fa9cd6c8af3d7b35e))


### Code Refactoring

* **alerts:** relocate Alert/Rule/ListenerEvent rows to domain pkgs, make persistence-free (WS-B) ([#1676](https://github.com/MustardSeedNetworks/seed/issues/1676)) ([0323857](https://github.com/MustardSeedNetworks/seed/commit/0323857e9d56274430e766e76e3790415ed93b4a))
* **ci:** add domain-purity depguard rules for six capability packages (WS-C4) ([#1697](https://github.com/MustardSeedNetworks/seed/issues/1697)) ([134e9eb](https://github.com/MustardSeedNetworks/seed/commit/134e9ebd57c7fb54c09081c2fd0bed7a774deb4d))
* **ci:** empty the json-casing baseline; exempt external adapters by marker (ADR-0010 revised) ([#1684](https://github.com/MustardSeedNetworks/seed/issues/1684)) ([1df12dd](https://github.com/MustardSeedNetworks/seed/commit/1df12dd6c5a80fd8a9ade6b746aea8aabbe0be66))
* **csrf:** back CSRF with foundation module; converge keying to sha256(bearer) ([#1755](https://github.com/MustardSeedNetworks/seed/issues/1755)) ([db4dd31](https://github.com/MustardSeedNetworks/seed/commit/db4dd31954137650026e9823c8431b91663c84e4))
* **database:** decompose the discovery repository god-file by entity (WS-D) ([#1702](https://github.com/MustardSeedNetworks/seed/issues/1702)) ([57e1fbe](https://github.com/MustardSeedNetworks/seed/commit/57e1fbe40c031584e0d32cac9eb6c381416aa473))
* decompose four WS-D god-files by role (arp, users, snmp, engine) ([#1709](https://github.com/MustardSeedNetworks/seed/issues/1709)) ([cb8e937](https://github.com/MustardSeedNetworks/seed/commit/cb8e9375184d9e8881a1bb8465abcd020d19b12f))
* decompose seven more WS-D god-files by role (database, alerts, registry, netif, iperf installer) ([#1710](https://github.com/MustardSeedNetworks/seed/issues/1710)) ([ec72335](https://github.com/MustardSeedNetworks/seed/commit/ec723354cd0271bb704730784cce1556aa1c7ba3))
* **dhcp:** split lease-file parsing out of the dhcp god-file (WS-D) ([#1700](https://github.com/MustardSeedNetworks/seed/issues/1700)) ([d4c7680](https://github.com/MustardSeedNetworks/seed/commit/d4c76808c3e747ea8e94cc1a0726211d1acbe15e))
* **discovery:** decompose the fingerprint god-file by role (WS-D) ([#1708](https://github.com/MustardSeedNetworks/seed/issues/1708)) ([b90b0e2](https://github.com/MustardSeedNetworks/seed/commit/b90b0e26bed21434497c3edaea1a6bb77edef93e))
* **discovery:** decompose the traceroute god-file by protocol (WS-D) ([#1705](https://github.com/MustardSeedNetworks/seed/issues/1705)) ([05fccd7](https://github.com/MustardSeedNetworks/seed/commit/05fccd76ef4b15dcef67b17fe1bb4d481f0b5b9f))
* **health:** make health surface persistence-free (WS-B) ([#1678](https://github.com/MustardSeedNetworks/seed/issues/1678)) ([3215b97](https://github.com/MustardSeedNetworks/seed/commit/3215b97f13640d680083445865add9d5b27fcd16))
* **iperf:** decompose the iperf god-file by role (WS-D) ([#1706](https://github.com/MustardSeedNetworks/seed/issues/1706)) ([62db623](https://github.com/MustardSeedNetworks/seed/commit/62db62346e008343e74d02b7849c1c82013b1aa8))
* **license:** consume shared foundation module for license core ([#1753](https://github.com/MustardSeedNetworks/seed/issues/1753)) ([f35f069](https://github.com/MustardSeedNetworks/seed/commit/f35f0697017aa657c9530ace59996a6d148029fd))
* **polling:** relocate PollingTarget to domain pkg + orchestrator ports, make persistence-free (WS-B) ([#1675](https://github.com/MustardSeedNetworks/seed/issues/1675)) ([74c4162](https://github.com/MustardSeedNetworks/seed/commit/74c4162e637d459ad2be551b13e49e0489796b2c))
* **probe:** narrow persistence port to domain types (WS-B1) ([#1672](https://github.com/MustardSeedNetworks/seed/issues/1672)) ([e07d928](https://github.com/MustardSeedNetworks/seed/commit/e07d9285c75763bdd12bc59b3c59f10a06b6a4bb))
* **retention:** relocate rollup SQL adapters to internal/database (WS-B5) ([#1677](https://github.com/MustardSeedNetworks/seed/issues/1677)) ([7370c51](https://github.com/MustardSeedNetworks/seed/commit/7370c515dfd01046fd9c666a4a9a2c73c1edca34))
* **settings:** decompose the management god-file by role (WS-D) ([#1699](https://github.com/MustardSeedNetworks/seed/issues/1699)) ([54b3399](https://github.com/MustardSeedNetworks/seed/commit/54b33993b3a6553c525855a26abce9fe2474cd78))
* **snmp:** decompose the interface god-file by query area (WS-D) ([#1701](https://github.com/MustardSeedNetworks/seed/issues/1701)) ([cdbbc18](https://github.com/MustardSeedNetworks/seed/commit/cdbbc1828be47086d87f569761a7397402ec273d))
* **survey:** decompose the report god-file by role (WS-D) ([#1703](https://github.com/MustardSeedNetworks/seed/issues/1703)) ([b19db25](https://github.com/MustardSeedNetworks/seed/commit/b19db25c085437971690df31a103daa5f1869926))
* **survey:** decompose the survey manager god-file by role (WS-D) ([#1704](https://github.com/MustardSeedNetworks/seed/issues/1704)) ([c06374a](https://github.com/MustardSeedNetworks/seed/commit/c06374a2641f881582e3245220dba2df66b9aaf6))
* **topology:** relocate row types to domain pkgs, make persistence-free (WS-B) ([#1673](https://github.com/MustardSeedNetworks/seed/issues/1673)) ([e768fcc](https://github.com/MustardSeedNetworks/seed/commit/e768fcc7b884fd387b87faf46a799ca4740f7256))
* **ui:** function-first sidebar nav IA, retire botanical metaphor (M1, [#1452](https://github.com/MustardSeedNetworks/seed/issues/1452)) ([#1681](https://github.com/MustardSeedNetworks/seed/issues/1681)) ([546d937](https://github.com/MustardSeedNetworks/seed/commit/546d93724dd5f26a7ba984b32a0923bc61fe1ff2))
* **vuln:** decompose the scanner god-file by role (WS-D) ([#1707](https://github.com/MustardSeedNetworks/seed/issues/1707)) ([2701fef](https://github.com/MustardSeedNetworks/seed/commit/2701fefb81f63ea051e664f0688dda0dc5ecc2f9))


### Documentation

* **adr-0010:** revise to pure boundary mapping — wire is 100% camelCase, no exceptions ([#1683](https://github.com/MustardSeedNetworks/seed/issues/1683)) ([0259e3d](https://github.com/MustardSeedNetworks/seed/commit/0259e3d39c94e60887446307f33487e02fc6cde1))
* **ws-b:** close B3 — identity is the documented ADR-0024 exception ([#1679](https://github.com/MustardSeedNetworks/seed/issues/1679)) ([2bd9ab6](https://github.com/MustardSeedNetworks/seed/commit/2bd9ab6ccde0436c13ec38c172e5f3525723cb9f))


### Tests

* make Darwin cache test lint-clean ([#1805](https://github.com/MustardSeedNetworks/seed/issues/1805)) ([74297a2](https://github.com/MustardSeedNetworks/seed/commit/74297a2704a5c2576ca9b4b5c9def4a0c4fbe231))
* make end-to-end validation hermetic ([#1786](https://github.com/MustardSeedNetworks/seed/issues/1786)) ([fa4c15b](https://github.com/MustardSeedNetworks/seed/commit/fa4c15b6ae211a4d1a7b4a7b88eb63be3fcb2c1e))
* **ui:** gate Storybook interactions and accessibility ([#1802](https://github.com/MustardSeedNetworks/seed/issues/1802)) ([22addfb](https://github.com/MustardSeedNetworks/seed/commit/22addfb0ba66cc8150fc66b07f18ed99d519904a))


### Continuous Integration

* enforce banned vocabulary policy ([#1801](https://github.com/MustardSeedNetworks/seed/issues/1801)) ([071b260](https://github.com/MustardSeedNetworks/seed/commit/071b260e08d0f289b1169125ebf1b91b9dea857c))
* **governance:** exempt release-please PRs from human PR-body template ([#1741](https://github.com/MustardSeedNetworks/seed/issues/1741)) ([e083074](https://github.com/MustardSeedNetworks/seed/commit/e083074a5012085b678f451f8fa5a8c55dfbf5d0))
* **license-check:** consume the fleet-shared reusable workflow ([#1758](https://github.com/MustardSeedNetworks/seed/issues/1758)) ([2f2cdfe](https://github.com/MustardSeedNetworks/seed/commit/2f2cdfe7c18f8e6e4abc5647f783c0c2f6e9abc0))
* **perf:** build UI once, add job timeouts, least-privilege ([#1733](https://github.com/MustardSeedNetworks/seed/issues/1733)) ([02e2a17](https://github.com/MustardSeedNetworks/seed/commit/02e2a17bc8015357b8a61ad16e8242ca17c8526f))
* **release:** use msn-ci-bot App token for release-please ([#1745](https://github.com/MustardSeedNetworks/seed/issues/1745)) ([515b298](https://github.com/MustardSeedNetworks/seed/commit/515b298f7c21e49b850f617576d15f805d38bc9f))
* **release:** verify primary artifact coverage ([#1800](https://github.com/MustardSeedNetworks/seed/issues/1800)) ([fd52fc6](https://github.com/MustardSeedNetworks/seed/commit/fd52fc6662938054ee8af13605982df783cb20a6))
* **security:** add Semgrep SAST gate, pin curl|sh install ([#1737](https://github.com/MustardSeedNetworks/seed/issues/1737)) ([ecbc6ec](https://github.com/MustardSeedNetworks/seed/commit/ecbc6ec12d383d3e34fe9408f7d387d90308af9b)), closes [#1736](https://github.com/MustardSeedNetworks/seed/issues/1736)
* **semgrep:** consume the fleet-shared reusable Semgrep workflow ([#1760](https://github.com/MustardSeedNetworks/seed/issues/1760)) ([a88ef4d](https://github.com/MustardSeedNetworks/seed/commit/a88ef4d32e4e379ef0077f5781bd866850aa0c43))


### Miscellaneous

* **build:** remove Docker/GHCR publishing ([#1729](https://github.com/MustardSeedNetworks/seed/issues/1729)) ([513e1e0](https://github.com/MustardSeedNetworks/seed/commit/513e1e01d4291e13fa4e32231371644a26778e2e))
* delete dead subsystems (config-migration, wake-on-LAN, iperf auto-installer) ([#1762](https://github.com/MustardSeedNetworks/seed/issues/1762)) ([d34e6ce](https://github.com/MustardSeedNetworks/seed/commit/d34e6cecbacb7bafb322d2a699d8a8b9224292b0))
* **deps:** always-latest toolchain sweep (lockstep with stem) ([#1687](https://github.com/MustardSeedNetworks/seed/issues/1687)) ([60b54c4](https://github.com/MustardSeedNetworks/seed/commit/60b54c415ab2a120a5c39a98b0a2838859086868))
* **deps:** refresh go module graph ([#1690](https://github.com/MustardSeedNetworks/seed/issues/1690)) ([82144b5](https://github.com/MustardSeedNetworks/seed/commit/82144b5e5c5c479289df6b759aaedb3119509b06))
* **github:** standardize repo governance ([#1689](https://github.com/MustardSeedNetworks/seed/issues/1689)) ([f409599](https://github.com/MustardSeedNetworks/seed/commit/f40959915e63522e426b5c60236794122085977e))
* **license:** add license-key-circumvention clause to BUSL Additional Use Grant ([#1735](https://github.com/MustardSeedNetworks/seed/issues/1735)) ([e961114](https://github.com/MustardSeedNetworks/seed/commit/e96111461834308534e4712e5a5b4dd1586e9d23))
* **main:** release 0.211.0 ([#1698](https://github.com/MustardSeedNetworks/seed/issues/1698)) ([db007d9](https://github.com/MustardSeedNetworks/seed/commit/db007d91703bdb4ca3d92eb9ee5d64bda72154cd))
* **main:** release 0.212.0 ([#1749](https://github.com/MustardSeedNetworks/seed/issues/1749)) ([cb85fb5](https://github.com/MustardSeedNetworks/seed/commit/cb85fb5305eebc8da4824c8ceae8b5babce3d645))
* **main:** release 0.212.1 ([#1674](https://github.com/MustardSeedNetworks/seed/issues/1674)) ([33e4388](https://github.com/MustardSeedNetworks/seed/commit/33e4388b4faa927b72e176803f0271576c9fd848))
* onboard Renovate via shared org preset ([#1750](https://github.com/MustardSeedNetworks/seed/issues/1750)) ([b98dfdc](https://github.com/MustardSeedNetworks/seed/commit/b98dfdcb2a9109a5c80398a78ea7c56c54ddc0fe))
* **release:** expose release train metadata ([#1693](https://github.com/MustardSeedNetworks/seed/issues/1693)) ([58c79fc](https://github.com/MustardSeedNetworks/seed/commit/58c79fc26b96d19c213afc4773dcf54e65d7212e))
* **ui:** replace eslint references with biome ([#1695](https://github.com/MustardSeedNetworks/seed/issues/1695)) ([139b5d5](https://github.com/MustardSeedNetworks/seed/commit/139b5d5a552aeda50cc6ec4721736ef7f835d297))

## [0.212.0](https://github.com/MustardSeedNetworks/seed/compare/v0.211.0...v0.212.0) (2026-07-08)


### ⚠ BREAKING CHANGES

* **probe:** the health-check run/settings/anomalies endpoints moved from /telemetry/health-checks/* to /telemetry/probes/*. Pre-alpha, no compat.
* **probe:** /run response drops the unrendered CustomTestResult fields (security headers, redirect chains, body-match, per-endpoint vertical detail that was never populated). Pre-alpha, no compat.
* **health:** delete the dead health_check_results read-path (ADR-0026) ([#1636](https://github.com/MustardSeedNetworks/seed/issues/1636))

### Features

* **anomaly:** add error severity to the four-level ladder (ADR-0021 ph5) ([#1637](https://github.com/MustardSeedNetworks/seed/issues/1637)) ([5127ca0](https://github.com/MustardSeedNetworks/seed/commit/5127ca0fe53a59bd36e1b86aab2f2a544f872bc1))
* **anomaly:** daily-rollup census of the anomaly store (ADR-0028) ([#1650](https://github.com/MustardSeedNetworks/seed/issues/1650)) ([97aab3e](https://github.com/MustardSeedNetworks/seed/commit/97aab3ec2598a3ceb9d8976746dcf7483b058041))
* **anomaly:** persist the anomaly engine in SQL (ADR-0021 phase 1) ([#1629](https://github.com/MustardSeedNetworks/seed/issues/1629)) ([83f2ce4](https://github.com/MustardSeedNetworks/seed/commit/83f2ce46eeebf55335c3de548117dc0ca7e71527))
* **anomaly:** persist the Wi-Fi anomaly stream + load-on-start (ADR-0021 phase 3) ([#1632](https://github.com/MustardSeedNetworks/seed/issues/1632)) ([d24f896](https://github.com/MustardSeedNetworks/seed/commit/d24f896670a1c62cd4d19e1522cf3e14af3f9978))
* **anomaly:** probe is the active-monitoring anomaly producer (ADR-0025) ([#1635](https://github.com/MustardSeedNetworks/seed/issues/1635)) ([500c890](https://github.com/MustardSeedNetworks/seed/commit/500c8902a7ecfeb51ea49a71e8b8b8665d9507d7))
* **anomaly:** re-derive catalog-static impact/followUps on store read (ADR-0029) ([#1653](https://github.com/MustardSeedNetworks/seed/issues/1653)) ([be81b0d](https://github.com/MustardSeedNetworks/seed/commit/be81b0db76e31a7fccc749b0cc9b58a0f5bf3e56))
* **anomaly:** resolve probe anomalies immediately on a clean result ([#1638](https://github.com/MustardSeedNetworks/seed/issues/1638)) ([1365e9a](https://github.com/MustardSeedNetworks/seed/commit/1365e9a1b154a45c59ea1f9036e2fdf7af115957))
* **anomaly:** TTL-purge resolved anomalies in retention (ADR-0021 phase 2) ([#1630](https://github.com/MustardSeedNetworks/seed/issues/1630)) ([0ca47d7](https://github.com/MustardSeedNetworks/seed/commit/0ca47d7566e978a421b7189b3341a458dfea089e))
* **probe:** add eight health-check vertical checkers (ADR-0027 P1) ([#1641](https://github.com/MustardSeedNetworks/seed/issues/1641)) ([99649e5](https://github.com/MustardSeedNetworks/seed/commit/99649e5c55185c3ea511677401edc01a480afb7a))
* **probe:** detect TLS certificate expiry as a probe anomaly ([#1639](https://github.com/MustardSeedNetworks/seed/issues/1639)) ([a93cac5](https://github.com/MustardSeedNetworks/seed/commit/a93cac5fd260315b5fdd6009dcf7f95cfb0cff20))
* **probe:** enrich HTTP/HTTPS checker with per-phase timings and cert summary (ADR-0027 P3a) ([#1643](https://github.com/MustardSeedNetworks/seed/issues/1643)) ([94c47ab](https://github.com/MustardSeedNetworks/seed/commit/94c47ab9a20b901c8e02d5270a980f218d6f7977))
* **probe:** make the probes table store-of-record for health-check settings (ADR-0027 P2) ([#1642](https://github.com/MustardSeedNetworks/seed/issues/1642)) ([b37fe80](https://github.com/MustardSeedNetworks/seed/commit/b37fe8024b75c2398652c2376d78daeafae67de2))
* **probe:** rename health-check transport to /telemetry/probes/* (ADR-0027 P5) ([#1645](https://github.com/MustardSeedNetworks/seed/issues/1645)) ([8296cc2](https://github.com/MustardSeedNetworks/seed/commit/8296cc2a64645ae94cf38859b701da4270d6a873))
* **probe:** run health checks through the probe engine; delete the legacy stack (ADR-0027 P3+P4) ([#1644](https://github.com/MustardSeedNetworks/seed/issues/1644)) ([15bf342](https://github.com/MustardSeedNetworks/seed/commit/15bf3423b4bcb45636578cae5f291d5449d5efd8))
* **ui:** add RequireRole/RequireAdmin gate + hide user mgmt from non-admins ([#1254](https://github.com/MustardSeedNetworks/seed/issues/1254)) ([#1586](https://github.com/MustardSeedNetworks/seed/issues/1586)) ([0ee5694](https://github.com/MustardSeedNetworks/seed/commit/0ee569495c9e1ea2efbd41a5c6b7ff3207d24cde))
* **ui:** per-item module accent colour in the sidebar (M1 follow-up) ([#1682](https://github.com/MustardSeedNetworks/seed/issues/1682)) ([2aa1f1c](https://github.com/MustardSeedNetworks/seed/commit/2aa1f1c730fd9da38315f6417dff246eee0d9558))


### Bug Fixes

* **api:** require operator role on persistent-write routes ([#1631](https://github.com/MustardSeedNetworks/seed/issues/1631)) ([fc7e3f5](https://github.com/MustardSeedNetworks/seed/commit/fc7e3f5e2bb3d6af97652e74f45198c2509546ae))
* **build:** honest quality gates — propagate exit codes, fix hidden lint/race findings ([#1723](https://github.com/MustardSeedNetworks/seed/issues/1723)) ([474fcaf](https://github.com/MustardSeedNetworks/seed/commit/474fcafc4a5d974981dd6392035db2f89e67dc65))
* **database:** de-collide anomaly census test fixtures (flaky) ([#1670](https://github.com/MustardSeedNetworks/seed/issues/1670)) ([c6414cd](https://github.com/MustardSeedNetworks/seed/commit/c6414cd709511719595dce59560ccca8cffddd7b))
* **probe:** seed factory health-check targets on first run ([#1646](https://github.com/MustardSeedNetworks/seed/issues/1646)) ([4283b6e](https://github.com/MustardSeedNetworks/seed/commit/4283b6e228851c4e201db7799c556be1c4de49a1))
* **security:** bump Go 1.26.5 and gate Trivy SARIF ([#1747](https://github.com/MustardSeedNetworks/seed/issues/1747)) ([77378ed](https://github.com/MustardSeedNetworks/seed/commit/77378ed496106a14aa0565d121afde790530dd68))
* **security:** resolve CodeQL alerts (allocation caps, TLS inspect, secure RNG) ([#1728](https://github.com/MustardSeedNetworks/seed/issues/1728)) ([2a39e22](https://github.com/MustardSeedNetworks/seed/commit/2a39e22a6ae93d6e00843689e9bd1cdd4d887092))
* **ui:** close SEED_UI_ARCH_PLAN D-batch — distinct brand green (L1) + profile entry points (VL1) + on-brand AA (VL2) ([#1680](https://github.com/MustardSeedNetworks/seed/issues/1680)) ([af1e7d1](https://github.com/MustardSeedNetworks/seed/commit/af1e7d1496b965f3c507df7fa9cd6c8af3d7b35e))


### Code Refactoring

* **alerts:** relocate Alert/Rule/ListenerEvent rows to domain pkgs, make persistence-free (WS-B) ([#1676](https://github.com/MustardSeedNetworks/seed/issues/1676)) ([0323857](https://github.com/MustardSeedNetworks/seed/commit/0323857e9d56274430e766e76e3790415ed93b4a))
* **anomaly:** converge producers onto one server-owned engine (ADR-0029 P2+P3) ([#1652](https://github.com/MustardSeedNetworks/seed/issues/1652)) ([58007b4](https://github.com/MustardSeedNetworks/seed/commit/58007b4c36b3bbb011712901f52ed178b2aac6c8))
* **anomaly:** delete bespoke health detector, read unified store (ADR-0021 phase 4) ([#1633](https://github.com/MustardSeedNetworks/seed/issues/1633)) ([438e3d1](https://github.com/MustardSeedNetworks/seed/commit/438e3d1b7dbb8256ce2cf31c60fde2485d9ca627))
* **anomaly:** source on detection + source-scoped prune (ADR-0029 P1) ([#1651](https://github.com/MustardSeedNetworks/seed/issues/1651)) ([21dc576](https://github.com/MustardSeedNetworks/seed/commit/21dc576d5cdc573ce64128230615175278bff469))
* **api:** clean-hexagonal alerts retrofit (ADR-0020) ([#1612](https://github.com/MustardSeedNetworks/seed/issues/1612)) ([412e2b9](https://github.com/MustardSeedNetworks/seed/commit/412e2b984f715a861dd992b5bc99ea551235b4cc))
* **api:** clean-hexagonal discovery retrofit (ADR-0020) ([#1616](https://github.com/MustardSeedNetworks/seed/issues/1616)) ([6d0c035](https://github.com/MustardSeedNetworks/seed/commit/6d0c0352bfc159ade52df7b2a2c19244e6864cb7))
* **api:** clean-hexagonal health-monitoring retrofit (ADR-0020) ([#1618](https://github.com/MustardSeedNetworks/seed/issues/1618)) ([4678697](https://github.com/MustardSeedNetworks/seed/commit/46786970f84b34681749630cd53373144ead5258))
* **api:** clean-hexagonal network exemplar + ADR-0020 ([#1611](https://github.com/MustardSeedNetworks/seed/issues/1611)) ([dbaf8dc](https://github.com/MustardSeedNetworks/seed/commit/dbaf8dcac55b6805b00fa5695293ef8bac1005f4))
* **api:** clean-hexagonal profiles retrofit (ADR-0020) ([#1614](https://github.com/MustardSeedNetworks/seed/issues/1614)) ([b5516b2](https://github.com/MustardSeedNetworks/seed/commit/b5516b2267fce5a8a8508ea9a6059c4b3c62767b))
* **api:** clean-hexagonal settings retrofit (ADR-0020) ([#1613](https://github.com/MustardSeedNetworks/seed/issues/1613)) ([5d98097](https://github.com/MustardSeedNetworks/seed/commit/5d980976222a0ed2aad5ce459c7eb85cb4ec70b6))
* **api:** clean-hexagonal wifi retrofit (ADR-0020) ([#1615](https://github.com/MustardSeedNetworks/seed/issues/1615)) ([e903744](https://github.com/MustardSeedNetworks/seed/commit/e90374445d7b1eb66b2d1cb91cc40e9b6319973d))
* **api:** delete ServiceContainer, flatten services onto Server (D1) ([#1627](https://github.com/MustardSeedNetworks/seed/issues/1627)) ([feb198e](https://github.com/MustardSeedNetworks/seed/commit/feb198e3df9db18ebb83aa497535f550f8d18fc2))
* **api:** extract drainJobSubstrate + test the shutdown drain ([#1628](https://github.com/MustardSeedNetworks/seed/issues/1628)) ([1b8d2cf](https://github.com/MustardSeedNetworks/seed/commit/1b8d2cf5c69833b0152a44b734b41b8aeb73c213))
* **api:** finish the profiles handler strangle (ADR-0020, WS-A11c) ([#1669](https://github.com/MustardSeedNetworks/seed/issues/1669)) ([c92f82b](https://github.com/MustardSeedNetworks/seed/commit/c92f82b865c1881b4dda210bef3ab07c0f81e657))
* **api:** route handler license reads through s.licenseManager() (D1 prep) ([#1626](https://github.com/MustardSeedNetworks/seed/issues/1626)) ([54318de](https://github.com/MustardSeedNetworks/seed/commit/54318de5ef736edddf58b1776f736ca05d14f787))
* **api:** route the config-read/write residuals through use-cases (ADR-0020, WS-A11a) ([#1665](https://github.com/MustardSeedNetworks/seed/issues/1665)) ([50d92e5](https://github.com/MustardSeedNetworks/seed/commit/50d92e5a89cc4ba7ef10db8691edbd3876bcf462))
* **api:** strangle alert inbox into a use-case (ADR-0020, WS-A8) ([#1662](https://github.com/MustardSeedNetworks/seed/issues/1662)) ([c25d4cf](https://github.com/MustardSeedNetworks/seed/commit/c25d4cf20fe0f1db1dfe8c8e443f42996e5a209d))
* **api:** strangle config backup/restore into a use-case (ADR-0020, WS-A9) ([#1663](https://github.com/MustardSeedNetworks/seed/issues/1663)) ([5460177](https://github.com/MustardSeedNetworks/seed/commit/54601779883293399a0472a98be3e78463b0f799))
* **api:** strangle device-discovery settings into a use-case (ADR-0020, WS-A1) ([#1655](https://github.com/MustardSeedNetworks/seed/issues/1655)) ([f39f91e](https://github.com/MustardSeedNetworks/seed/commit/f39f91e45d81fd13f26758f52d0a366edd1e3220))
* **api:** strangle diagnostic export into a use-case (ADR-0020, WS-A10) ([#1664](https://github.com/MustardSeedNetworks/seed/issues/1664)) ([b1774de](https://github.com/MustardSeedNetworks/seed/commit/b1774de2d1963efa22e21511783cc7d617808ac8))
* **api:** strangle engine-status into a use-case over the engine registry (ADR-0020) ([#1625](https://github.com/MustardSeedNetworks/seed/issues/1625)) ([1f2c242](https://github.com/MustardSeedNetworks/seed/commit/1f2c242a6af96780696974bf9dd2e212fff5265b))
* **api:** strangle health-checks settings into a use-case (ADR-0020, WS-A4) ([#1658](https://github.com/MustardSeedNetworks/seed/issues/1658)) ([6967217](https://github.com/MustardSeedNetworks/seed/commit/696721726d007f55b6a596b86e7f2ecfbc581a4e))
* **api:** strangle identity (users/oauth/tokens) into use-cases over repository ports (C4) ([#1624](https://github.com/MustardSeedNetworks/seed/issues/1624)) ([8c335f8](https://github.com/MustardSeedNetworks/seed/commit/8c335f82a8396e0ed5242f873a8a37abc6d0db58))
* **api:** strangle main settings into a use-case (ADR-0020, WS-A2) ([#1656](https://github.com/MustardSeedNetworks/seed/issues/1656)) ([c9f16ce](https://github.com/MustardSeedNetworks/seed/commit/c9f16cefacc7415254b49c5c3894e3a0b8ce950e))
* **api:** strangle polling-targets CRUD into a use-case (ADR-0020, WS-A7) ([#1661](https://github.com/MustardSeedNetworks/seed/issues/1661)) ([3640352](https://github.com/MustardSeedNetworks/seed/commit/364035220a43b59357a5716e12bf514aae3f9a6a))
* **api:** strangle security settings into a use-case + fix SNMP deadlock (ADR-0020, WS-A3) ([#1657](https://github.com/MustardSeedNetworks/seed/issues/1657)) ([7146550](https://github.com/MustardSeedNetworks/seed/commit/714655090163ec6fe53fd43e9c97cc94ff479929))
* **api:** strangle the last residual handler config/db reaches (ADR-0020, WS-A) ([#1671](https://github.com/MustardSeedNetworks/seed/issues/1671)) ([ba8d183](https://github.com/MustardSeedNetworks/seed/commit/ba8d183ba3d0adcdae92314900526dc763c4d39e))
* **api:** strangle the log query into a use-case (ADR-0020, WS-A11b) ([#1668](https://github.com/MustardSeedNetworks/seed/issues/1668)) ([9e22a05](https://github.com/MustardSeedNetworks/seed/commit/9e22a0516eea99a31ed116b895b4824f9f3f7f18))
* **api:** strangle topology read endpoints into a use-case (ADR-0020, WS-A6) ([#1660](https://github.com/MustardSeedNetworks/seed/issues/1660)) ([b306028](https://github.com/MustardSeedNetworks/seed/commit/b30602829e09df79d561e39fedb0a3dffd7abade))
* **api:** strangle update handlers into internal/update/lifecycle (C3) ([#1620](https://github.com/MustardSeedNetworks/seed/issues/1620)) ([decba0c](https://github.com/MustardSeedNetworks/seed/commit/decba0c78f65dc2522fcfe6e5148cefe386304fa))
* **api:** strangle vulnerability-scanner settings into the security use-case (ADR-0020, WS-A5) ([#1659](https://github.com/MustardSeedNetworks/seed/issues/1659)) ([1d0d33e](https://github.com/MustardSeedNetworks/seed/commit/1d0d33edf428950482953cec542b4bb9b7c7299f))
* **ci:** add domain-purity depguard rules for six capability packages (WS-C4) ([#1697](https://github.com/MustardSeedNetworks/seed/issues/1697)) ([134e9eb](https://github.com/MustardSeedNetworks/seed/commit/134e9ebd57c7fb54c09081c2fd0bed7a774deb4d))
* **ci:** empty the json-casing baseline; exempt external adapters by marker (ADR-0010 revised) ([#1684](https://github.com/MustardSeedNetworks/seed/issues/1684)) ([1df12dd](https://github.com/MustardSeedNetworks/seed/commit/1df12dd6c5a80fd8a9ade6b746aea8aabbe0be66))
* **config:** reject plaintext credentials, delete legacy v0/JWT path ([#1623](https://github.com/MustardSeedNetworks/seed/issues/1623)) ([05350bf](https://github.com/MustardSeedNetworks/seed/commit/05350bfbece01b143d7f7fde135fa52249d6bc6e))
* **database:** decompose the discovery repository god-file by entity (WS-D) ([#1702](https://github.com/MustardSeedNetworks/seed/issues/1702)) ([57e1fbe](https://github.com/MustardSeedNetworks/seed/commit/57e1fbe40c031584e0d32cac9eb6c381416aa473))
* decompose four WS-D god-files by role (arp, users, snmp, engine) ([#1709](https://github.com/MustardSeedNetworks/seed/issues/1709)) ([cb8e937](https://github.com/MustardSeedNetworks/seed/commit/cb8e9375184d9e8881a1bb8465abcd020d19b12f))
* decompose seven more WS-D god-files by role (database, alerts, registry, netif, iperf installer) ([#1710](https://github.com/MustardSeedNetworks/seed/issues/1710)) ([ec72335](https://github.com/MustardSeedNetworks/seed/commit/ec723354cd0271bb704730784cce1556aa1c7ba3))
* **dhcp:** split lease-file parsing out of the dhcp god-file (WS-D) ([#1700](https://github.com/MustardSeedNetworks/seed/issues/1700)) ([d4c7680](https://github.com/MustardSeedNetworks/seed/commit/d4c76808c3e747ea8e94cc1a0726211d1acbe15e))
* **discovery:** decompose the fingerprint god-file by role (WS-D) ([#1708](https://github.com/MustardSeedNetworks/seed/issues/1708)) ([b90b0e2](https://github.com/MustardSeedNetworks/seed/commit/b90b0e26bed21434497c3edaea1a6bb77edef93e))
* **discovery:** decompose the traceroute god-file by protocol (WS-D) ([#1705](https://github.com/MustardSeedNetworks/seed/issues/1705)) ([05fccd7](https://github.com/MustardSeedNetworks/seed/commit/05fccd76ef4b15dcef67b17fe1bb4d481f0b5b9f))
* **health:** delete the dead health_check_results read-path (ADR-0026) ([#1636](https://github.com/MustardSeedNetworks/seed/issues/1636)) ([ded0f2b](https://github.com/MustardSeedNetworks/seed/commit/ded0f2bd43ee077374a9bb5322a4f4413782bf37))
* **health:** make health surface persistence-free (WS-B) ([#1678](https://github.com/MustardSeedNetworks/seed/issues/1678)) ([3215b97](https://github.com/MustardSeedNetworks/seed/commit/3215b97f13640d680083445865add9d5b27fcd16))
* **iperf:** decompose the iperf god-file by role (WS-D) ([#1706](https://github.com/MustardSeedNetworks/seed/issues/1706)) ([62db623](https://github.com/MustardSeedNetworks/seed/commit/62db62346e008343e74d02b7849c1c82013b1aa8))
* **paths:** drop legacy config-name fallback and dead DetectLegacyConfig ([#1609](https://github.com/MustardSeedNetworks/seed/issues/1609)) ([7b0c6f9](https://github.com/MustardSeedNetworks/seed/commit/7b0c6f926416c2dd9ee054497d6ee64785b0c609))
* **polling:** relocate PollingTarget to domain pkg + orchestrator ports, make persistence-free (WS-B) ([#1675](https://github.com/MustardSeedNetworks/seed/issues/1675)) ([74c4162](https://github.com/MustardSeedNetworks/seed/commit/74c4162e637d459ad2be551b13e49e0489796b2c))
* **probe:** narrow persistence port to domain types (WS-B1) ([#1672](https://github.com/MustardSeedNetworks/seed/issues/1672)) ([e07d928](https://github.com/MustardSeedNetworks/seed/commit/e07d9285c75763bdd12bc59b3c59f10a06b6a4bb))
* **retention:** relocate rollup SQL adapters to internal/database (WS-B5) ([#1677](https://github.com/MustardSeedNetworks/seed/issues/1677)) ([7370c51](https://github.com/MustardSeedNetworks/seed/commit/7370c515dfd01046fd9c666a4a9a2c73c1edca34))
* **settings:** decompose the management god-file by role (WS-D) ([#1699](https://github.com/MustardSeedNetworks/seed/issues/1699)) ([54b3399](https://github.com/MustardSeedNetworks/seed/commit/54b33993b3a6553c525855a26abce9fe2474cd78))
* **snmp:** decompose the interface god-file by query area (WS-D) ([#1701](https://github.com/MustardSeedNetworks/seed/issues/1701)) ([cdbbc18](https://github.com/MustardSeedNetworks/seed/commit/cdbbc1828be47086d87f569761a7397402ec273d))
* **survey:** decompose the report god-file by role (WS-D) ([#1703](https://github.com/MustardSeedNetworks/seed/issues/1703)) ([b19db25](https://github.com/MustardSeedNetworks/seed/commit/b19db25c085437971690df31a103daa5f1869926))
* **survey:** decompose the survey manager god-file by role (WS-D) ([#1704](https://github.com/MustardSeedNetworks/seed/issues/1704)) ([c06374a](https://github.com/MustardSeedNetworks/seed/commit/c06374a2641f881582e3245220dba2df66b9aaf6))
* **topology:** relocate row types to domain pkgs, make persistence-free (WS-B) ([#1673](https://github.com/MustardSeedNetworks/seed/issues/1673)) ([e768fcc](https://github.com/MustardSeedNetworks/seed/commit/e768fcc7b884fd387b87faf46a799ca4740f7256))
* **ui:** function-first sidebar nav IA, retire botanical metaphor (M1, [#1452](https://github.com/MustardSeedNetworks/seed/issues/1452)) ([#1681](https://github.com/MustardSeedNetworks/seed/issues/1681)) ([546d937](https://github.com/MustardSeedNetworks/seed/commit/546d93724dd5f26a7ba984b32a0923bc61fe1ff2))
* **vuln:** decompose the scanner god-file by role (WS-D) ([#1707](https://github.com/MustardSeedNetworks/seed/issues/1707)) ([2701fef](https://github.com/MustardSeedNetworks/seed/commit/2701fefb81f63ea051e664f0688dda0dc5ecc2f9))


### Documentation

* **adr-0010:** revise to pure boundary mapping — wire is 100% camelCase, no exceptions ([#1683](https://github.com/MustardSeedNetworks/seed/issues/1683)) ([0259e3d](https://github.com/MustardSeedNetworks/seed/commit/0259e3d39c94e60887446307f33487e02fc6cde1))
* **adr:** ADR-0021 persist anomaly engine in SQL + converge all sources ([#1619](https://github.com/MustardSeedNetworks/seed/issues/1619)) ([d2d367a](https://github.com/MustardSeedNetworks/seed/commit/d2d367a67f0e95302d593ad65e0da8b4c3f7628f))
* **adr:** design daily rollups for the anomaly store (ADR-0028) ([#1649](https://github.com/MustardSeedNetworks/seed/issues/1649)) ([1150b81](https://github.com/MustardSeedNetworks/seed/commit/1150b8144ff471aa7534648dbf8172c3ba5baea6))
* **adr:** hygiene pass — honest statuses + two as-built ADRs ([#1622](https://github.com/MustardSeedNetworks/seed/issues/1622)) ([db669f7](https://github.com/MustardSeedNetworks/seed/commit/db669f7615fe7082a8d2b9de875475178d8ee492))
* **adr:** probe is the active-monitoring anomaly source (ADR-0025) ([#1634](https://github.com/MustardSeedNetworks/seed/issues/1634)) ([58370b8](https://github.com/MustardSeedNetworks/seed/commit/58370b8128df232344cd26beb435f06645160c9e))
* **adr:** scope migrating health-checks onto probe, then renaming (ADR-0027) ([#1640](https://github.com/MustardSeedNetworks/seed/issues/1640)) ([a7da0da](https://github.com/MustardSeedNetworks/seed/commit/a7da0da7a4522dd7b37e2f18c41a754b3c57026b))
* **architecture:** add the architecture completion plan (no-shortcuts strangle finish) ([#1654](https://github.com/MustardSeedNetworks/seed/issues/1654)) ([4b189f1](https://github.com/MustardSeedNetworks/seed/commit/4b189f12644392cad33446086d1854d55eed326a))
* **ws-b:** close B3 — identity is the documented ADR-0024 exception ([#1679](https://github.com/MustardSeedNetworks/seed/issues/1679)) ([2bd9ab6](https://github.com/MustardSeedNetworks/seed/commit/2bd9ab6ccde0436c13ec38c172e5f3525723cb9f))


### Continuous Integration

* **governance:** exempt release-please PRs from human PR-body template ([#1741](https://github.com/MustardSeedNetworks/seed/issues/1741)) ([e083074](https://github.com/MustardSeedNetworks/seed/commit/e083074a5012085b678f451f8fa5a8c55dfbf5d0))
* **perf:** build UI once, add job timeouts, least-privilege ([#1733](https://github.com/MustardSeedNetworks/seed/issues/1733)) ([02e2a17](https://github.com/MustardSeedNetworks/seed/commit/02e2a17bc8015357b8a61ad16e8242ca17c8526f))
* **release:** use msn-ci-bot App token for release-please ([#1745](https://github.com/MustardSeedNetworks/seed/issues/1745)) ([515b298](https://github.com/MustardSeedNetworks/seed/commit/515b298f7c21e49b850f617576d15f805d38bc9f))
* **security:** add Semgrep SAST gate, pin curl|sh install ([#1737](https://github.com/MustardSeedNetworks/seed/issues/1737)) ([ecbc6ec](https://github.com/MustardSeedNetworks/seed/commit/ecbc6ec12d383d3e34fe9408f7d387d90308af9b)), closes [#1736](https://github.com/MustardSeedNetworks/seed/issues/1736)


### Miscellaneous

* **build:** remove Docker/GHCR publishing ([#1729](https://github.com/MustardSeedNetworks/seed/issues/1729)) ([513e1e0](https://github.com/MustardSeedNetworks/seed/commit/513e1e01d4291e13fa4e32231371644a26778e2e))
* **ci:** add filename-policy gate for decomposed packages ([#1617](https://github.com/MustardSeedNetworks/seed/issues/1617)) ([cd8642c](https://github.com/MustardSeedNetworks/seed/commit/cd8642ccea29b2324573d43447f2a2a2d8b8772b))
* **cleanup:** remove dead HTTP-redirector remnants ([#1621](https://github.com/MustardSeedNetworks/seed/issues/1621)) ([1fc1275](https://github.com/MustardSeedNetworks/seed/commit/1fc12751a4c548be59b7f21bc20708f31f95f22b))
* **deps:** always-latest toolchain sweep (lockstep with stem) ([#1687](https://github.com/MustardSeedNetworks/seed/issues/1687)) ([60b54c4](https://github.com/MustardSeedNetworks/seed/commit/60b54c415ab2a120a5c39a98b0a2838859086868))
* **deps:** refresh go module graph ([#1690](https://github.com/MustardSeedNetworks/seed/issues/1690)) ([82144b5](https://github.com/MustardSeedNetworks/seed/commit/82144b5e5c5c479289df6b759aaedb3119509b06))
* **deps:** update frontend deps to latest + clear esbuild advisory ([#1666](https://github.com/MustardSeedNetworks/seed/issues/1666)) ([9d669bf](https://github.com/MustardSeedNetworks/seed/commit/9d669bfbc22b448c26986835c8f4e05f29ea2408))
* **deps:** update Go modules to latest ([#1667](https://github.com/MustardSeedNetworks/seed/issues/1667)) ([2153916](https://github.com/MustardSeedNetworks/seed/commit/21539163bc5ea64f432991a9b2c2b0d3b96f3477))
* **github:** standardize repo governance ([#1689](https://github.com/MustardSeedNetworks/seed/issues/1689)) ([f409599](https://github.com/MustardSeedNetworks/seed/commit/f40959915e63522e426b5c60236794122085977e))
* **license:** add license-key-circumvention clause to BUSL Additional Use Grant ([#1735](https://github.com/MustardSeedNetworks/seed/issues/1735)) ([e961114](https://github.com/MustardSeedNetworks/seed/commit/e96111461834308534e4712e5a5b4dd1586e9d23))
* **main:** release 0.211.0 ([#1698](https://github.com/MustardSeedNetworks/seed/issues/1698)) ([db007d9](https://github.com/MustardSeedNetworks/seed/commit/db007d91703bdb4ca3d92eb9ee5d64bda72154cd))
* **main:** release 0.212.0 ([#1610](https://github.com/MustardSeedNetworks/seed/issues/1610)) ([8124e7a](https://github.com/MustardSeedNetworks/seed/commit/8124e7a537eb0acb7c2ccddd18bd44a19efba990))
* **main:** release 0.212.1 ([#1674](https://github.com/MustardSeedNetworks/seed/issues/1674)) ([33e4388](https://github.com/MustardSeedNetworks/seed/commit/33e4388b4faa927b72e176803f0271576c9fd848))
* **release:** expose release train metadata ([#1693](https://github.com/MustardSeedNetworks/seed/issues/1693)) ([58c79fc](https://github.com/MustardSeedNetworks/seed/commit/58c79fc26b96d19c213afc4773dcf54e65d7212e))
* **ui:** replace eslint references with biome ([#1695](https://github.com/MustardSeedNetworks/seed/issues/1695)) ([139b5d5](https://github.com/MustardSeedNetworks/seed/commit/139b5d5a552aeda50cc6ec4721736ef7f835d297))

## [0.211.0](https://github.com/MustardSeedNetworks/seed/compare/v0.212.1...v0.211.0) (2026-07-06)


### ⚠ BREAKING CHANGES

* **probe:** the health-check run/settings/anomalies endpoints moved from /telemetry/health-checks/* to /telemetry/probes/*. Pre-alpha, no compat.
* **probe:** /run response drops the unrendered CustomTestResult fields (security headers, redirect chains, body-match, per-endpoint vertical detail that was never populated). Pre-alpha, no compat.
* **health:** delete the dead health_check_results read-path (ADR-0026) ([#1636](https://github.com/MustardSeedNetworks/seed/issues/1636))
* the SSO config API (/api/v1 sso update) and the CVE-database file format now use camelCase keys (clientId, clientSecret, redirectUrl, tenantId, cvssScore, lastUpdated) instead of snake_case. Pre-1.0, no external consumers.
* **api:** the MFA (/api/v1 mfa) and auth-login responses now use camelCase json keys (totpEnabled, provisioningUri, qrCodePngBase64, mfaRequired, mfaToken, etc.) instead of snake_case. Pre-1.0, no external consumers; the bundled UI is updated in lockstep.
* **api:** the logs (/api logs query + stats), profiles (/api profiles), and config-version/restore APIs now use camelCase json keys (requestId, durationMs, totalCount, byLevel, isDefault, needsMigration, backupName, etc.) instead of snake_case. Pre-1.0, no external consumers; the bundled UI is updated in lockstep.
* **discovery:** the network problem-detection API (/api problem + network-problems responses) now uses camelCase json keys (deviceId, bySeverity, signalDbm, interfaceErrors, scanDurationMs, etc.) instead of snake_case. Pre-1.0, no external consumers; the bundled UI is updated in lockstep via regenerated types.
* **discovery:** the wi-fi discovery API (/api/v1/wifi discovery responses) now uses camelCase json keys (isHidden, securityType, frequencyMhz, signalDbm, etc.) instead of snake_case. Pre-1.0, no external consumers; the bundled UI is updated in lockstep via regenerated types.

### Features

* **a11y:** axe-core test harness + DiscoveryModal clear-button label ([#1272](https://github.com/MustardSeedNetworks/seed/issues/1272)) ([8d8913d](https://github.com/MustardSeedNetworks/seed/commit/8d8913d46f15c37f0964c030f33cadc84007bb8d))
* **alerts:** listener-event alert pipeline (stage a4.5) ([#1354](https://github.com/MustardSeedNetworks/seed/issues/1354)) ([5c906ac](https://github.com/MustardSeedNetworks/seed/commit/5c906acca94287a3fb5cd226aec221c8b7db916b))
* **alerts:** load listener rules from db with hot reload ([#1386](https://github.com/MustardSeedNetworks/seed/issues/1386)) ([2b0082c](https://github.com/MustardSeedNetworks/seed/commit/2b0082c4691e324f6ea71a33a8490d8d947c6e3a))
* **alerts:** observation-delta alert pipeline (stage a4.6) ([#1355](https://github.com/MustardSeedNetworks/seed/issues/1355)) ([cea75e1](https://github.com/MustardSeedNetworks/seed/commit/cea75e1de817097006b864eaa592a6a32e68f897))
* **alerts:** replay observation state on startup ([#1399](https://github.com/MustardSeedNetworks/seed/issues/1399)) ([06600ee](https://github.com/MustardSeedNetworks/seed/commit/06600eec96ce89966942c815666b7e19ff1e2431))
* **alerts:** time-windowed rule thresholds ([#1398](https://github.com/MustardSeedNetworks/seed/issues/1398)) ([ee2a991](https://github.com/MustardSeedNetworks/seed/commit/ee2a991abe77bcb0ef901c72ccfcbb4e57ec1031))
* **anomaly:** add error severity to the four-level ladder (ADR-0021 ph5) ([#1637](https://github.com/MustardSeedNetworks/seed/issues/1637)) ([5127ca0](https://github.com/MustardSeedNetworks/seed/commit/5127ca0fe53a59bd36e1b86aab2f2a544f872bc1))
* **anomaly:** daily-rollup census of the anomaly store (ADR-0028) ([#1650](https://github.com/MustardSeedNetworks/seed/issues/1650)) ([97aab3e](https://github.com/MustardSeedNetworks/seed/commit/97aab3ec2598a3ceb9d8976746dcf7483b058041))
* **anomaly:** general network-anomaly engine + data-driven catalog (W4a) ([#1531](https://github.com/MustardSeedNetworks/seed/issues/1531)) ([37ebd31](https://github.com/MustardSeedNetworks/seed/commit/37ebd31ce9bfb45ab34fc62df1aa46cd3193473b))
* **anomaly:** persist the anomaly engine in SQL (ADR-0021 phase 1) ([#1629](https://github.com/MustardSeedNetworks/seed/issues/1629)) ([83f2ce4](https://github.com/MustardSeedNetworks/seed/commit/83f2ce46eeebf55335c3de548117dc0ca7e71527))
* **anomaly:** persist the Wi-Fi anomaly stream + load-on-start (ADR-0021 phase 3) ([#1632](https://github.com/MustardSeedNetworks/seed/issues/1632)) ([d24f896](https://github.com/MustardSeedNetworks/seed/commit/d24f896670a1c62cd4d19e1522cf3e14af3f9978))
* **anomaly:** probe is the active-monitoring anomaly producer (ADR-0025) ([#1635](https://github.com/MustardSeedNetworks/seed/issues/1635)) ([500c890](https://github.com/MustardSeedNetworks/seed/commit/500c8902a7ecfeb51ea49a71e8b8b8665d9507d7))
* **anomaly:** re-derive catalog-static impact/followUps on store read (ADR-0029) ([#1653](https://github.com/MustardSeedNetworks/seed/issues/1653)) ([be81b0d](https://github.com/MustardSeedNetworks/seed/commit/be81b0db76e31a7fccc749b0cc9b58a0f5bf3e56))
* **anomaly:** resolve probe anomalies immediately on a clean result ([#1638](https://github.com/MustardSeedNetworks/seed/issues/1638)) ([1365e9a](https://github.com/MustardSeedNetworks/seed/commit/1365e9a1b154a45c59ea1f9036e2fdf7af115957))
* **anomaly:** TTL-purge resolved anomalies in retention (ADR-0021 phase 2) ([#1630](https://github.com/MustardSeedNetworks/seed/issues/1630)) ([0ca47d7](https://github.com/MustardSeedNetworks/seed/commit/0ca47d7566e978a421b7189b3341a458dfea089e))
* **api:** /api/v1/engines admin endpoint (stage a5.8, item 3) ([#1364](https://github.com/MustardSeedNetworks/seed/issues/1364)) ([ef4fa05](https://github.com/MustardSeedNetworks/seed/commit/ef4fa05f9f191db98659fbede66c225bf03db0a8))
* **api:** add unified job runner HTTP surface (ADR-0005) ([#1468](https://github.com/MustardSeedNetworks/seed/issues/1468)) ([5c36baf](https://github.com/MustardSeedNetworks/seed/commit/5c36baf1f8bc7359b5551843a5ec79400d409ca6))
* **api:** alert-rule editor (stage a5.10, item 5) ([#1366](https://github.com/MustardSeedNetworks/seed/issues/1366)) ([871414c](https://github.com/MustardSeedNetworks/seed/commit/871414c866de7c626ec906c1af2922bf9b3a8722))
* **api:** alerts list + acknowledge/resolve endpoints (stage a5.2) ([#1358](https://github.com/MustardSeedNetworks/seed/issues/1358)) ([b66dc9b](https://github.com/MustardSeedNetworks/seed/commit/b66dc9b6f076192779c1ee772da22efae7a6a503))
* **api:** capability manifest + /__capabilities + route-policy CI gate ([#1412](https://github.com/MustardSeedNetworks/seed/issues/1412)) ([80202b2](https://github.com/MustardSeedNetworks/seed/commit/80202b23a26262c4fe508c03a9f65ff48ef896a0))
* **api:** capability registry + convert Canopy routes (Phase 1) ([#1406](https://github.com/MustardSeedNetworks/seed/issues/1406)) ([7b5dfc9](https://github.com/MustardSeedNetworks/seed/commit/7b5dfc990e223a785c9c2b46c141cfbb94f05ef0))
* **api:** convert Roots/Harvest/Topology/API-token routes to registry ([#1407](https://github.com/MustardSeedNetworks/seed/issues/1407)) ([d9a0dda](https://github.com/MustardSeedNetworks/seed/commit/d9a0dda9048470955af04021c039c656caedff60))
* **api:** convert SAP + Shell routes to registry ([#1410](https://github.com/MustardSeedNetworks/seed/issues/1410)) ([c4cbd36](https://github.com/MustardSeedNetworks/seed/commit/c4cbd36fee35b4b9c47baecdcc8901c1f2cbfd52))
* **api:** convert Update routes to registry ([#1411](https://github.com/MustardSeedNetworks/seed/issues/1411)) ([c2d89a7](https://github.com/MustardSeedNetworks/seed/commit/c2d89a77bae589c1ee79b308ffcc4d22a596d188))
* **api:** enforce viewer read-only via writeGated route wrapper ([#1226](https://github.com/MustardSeedNetworks/seed/issues/1226)) ([#1265](https://github.com/MustardSeedNetworks/seed/issues/1265)) ([b99dae0](https://github.com/MustardSeedNetworks/seed/commit/b99dae0409e68379185b3a9fddd16d49c661c041))
* **api:** expose IncludeNameRes + IncludeProfiling on EngineScanRequest (P7 S4.1c) ([#1502](https://github.com/MustardSeedNetworks/seed/issues/1502)) ([dd7cc62](https://github.com/MustardSeedNetworks/seed/commit/dd7cc624af7f9d3c157d26cab12248936501cb81))
* **api:** gate /events SSE on live_telemetry — close Pro revenue leak ([#1278](https://github.com/MustardSeedNetworks/seed/issues/1278)) ([f08b8ef](https://github.com/MustardSeedNetworks/seed/commit/f08b8ef17b999c88af341ccd5d382d1d1f5a09aa))
* **api:** gate wifi_roam_analysis on survey response — close revenue leak ([#1280](https://github.com/MustardSeedNetworks/seed/issues/1280)) ([bdec2ff](https://github.com/MustardSeedNetworks/seed/commit/bdec2ff922725d83ca737e97a876415a87ebe016))
* **api:** list arp bindings via /topology/arp ([#1387](https://github.com/MustardSeedNetworks/seed/issues/1387)) ([9840f66](https://github.com/MustardSeedNetworks/seed/commit/9840f66448cc33fff56e4a95b5dd1e157b3398eb)), closes [#1382](https://github.com/MustardSeedNetworks/seed/issues/1382) [#1367](https://github.com/MustardSeedNetworks/seed/issues/1367)
* **api:** make HTTP method + body-limit authoritative in the route registry ([#1530](https://github.com/MustardSeedNetworks/seed/issues/1530)) ([8314d24](https://github.com/MustardSeedNetworks/seed/commit/8314d246c114096fc32d16e5ed42d0e139f3c28e))
* **api:** migrate bluetooth/wifi-discovery/device scans to job kinds (ADR-0005) ([#1474](https://github.com/MustardSeedNetworks/seed/issues/1474)) ([f28a890](https://github.com/MustardSeedNetworks/seed/commit/f28a890ac48d3a8ed331a0de2cc3299487cba8db))
* **api:** migrate discovery engine scan to a job kind (ADR-0005) ([#1473](https://github.com/MustardSeedNetworks/seed/issues/1473)) ([857eb64](https://github.com/MustardSeedNetworks/seed/commit/857eb645018e4bed9d68898bdcac9042a44fc83f))
* **api:** migrate iperf3 client test to a job kind (ADR-0005) ([#1471](https://github.com/MustardSeedNetworks/seed/issues/1471)) ([0fc9f2a](https://github.com/MustardSeedNetworks/seed/commit/0fc9f2a2023e6b0dd4ce7542e76556823eb62db0))
* **api:** migrate speedtest to a unified job kind (ADR-0005) ([#1470](https://github.com/MustardSeedNetworks/seed/issues/1470)) ([5a447f3](https://github.com/MustardSeedNetworks/seed/commit/5a447f312408c2737cbda5887f188c53260193e6))
* **api:** migrate vulnerability scan to a job kind (ADR-0005) ([#1472](https://github.com/MustardSeedNetworks/seed/issues/1472)) ([f937e86](https://github.com/MustardSeedNetworks/seed/commit/f937e8608487942e924fd2fc485a85d55662183d))
* **api:** per-tier engine gating (stage a5.9, item 4) ([#1365](https://github.com/MustardSeedNetworks/seed/issues/1365)) ([8f628dc](https://github.com/MustardSeedNetworks/seed/commit/8f628dce708278cd7d0f72a8cb7b73e42c9994cf))
* **api:** per-token role scope for personal-access tokens ([#1255](https://github.com/MustardSeedNetworks/seed/issues/1255)) ([#1268](https://github.com/MustardSeedNetworks/seed/issues/1268)) ([a5078dd](https://github.com/MustardSeedNetworks/seed/commit/a5078dd8ec126d3163225fe8f08becd231be72e4))
* **api:** polling targets crud (stage a5.3) ([#1359](https://github.com/MustardSeedNetworks/seed/issues/1359)) ([fb279f0](https://github.com/MustardSeedNetworks/seed/commit/fb279f0874b68310fe3a490d1b8c4313b2d80a22))
* **api:** read-only topology endpoints (stage a5.1) ([#1357](https://github.com/MustardSeedNetworks/seed/issues/1357)) ([22f5169](https://github.com/MustardSeedNetworks/seed/commit/22f5169e10e1baff003bcdce2ca46905f58cb499))
* **api:** register stage a4 engines via services.engines (wire-up) ([#1356](https://github.com/MustardSeedNetworks/seed/issues/1356)) ([2df506e](https://github.com/MustardSeedNetworks/seed/commit/2df506ed9b310232e95ed0997601ae9117dfba76))
* **api:** server lifecycle via engine.registry (stage a3.5d) ([#1345](https://github.com/MustardSeedNetworks/seed/issues/1345)) ([8930e5b](https://github.com/MustardSeedNetworks/seed/commit/8930e5b32b6a7443a5a22098ae006effeac75fed))
* **api:** structured audit log for authz denials ([#1257](https://github.com/MustardSeedNetworks/seed/issues/1257)) ([#1271](https://github.com/MustardSeedNetworks/seed/issues/1271)) ([47bdac6](https://github.com/MustardSeedNetworks/seed/commit/47bdac6ff46e188ee60c748b682a5a26d379a737))
* **api:** wire probe engine into server lifecycle (Stage A1.8) ([#1326](https://github.com/MustardSeedNetworks/seed/issues/1326)) ([cbdacac](https://github.com/MustardSeedNetworks/seed/commit/cbdacacc3fd7fb52a48543980b53226e0484fd3d))
* **api:** wire snmp poller into services.engines (stage a5.4) ([#1360](https://github.com/MustardSeedNetworks/seed/issues/1360)) ([58b52b1](https://github.com/MustardSeedNetworks/seed/commit/58b52b1aeb6bb25dd785917a8ffbbfaa7a58c2c8))
* **api:** wire syslog + snmp trap listeners via engine.registry (stage a3.5e-4) ([#1349](https://github.com/MustardSeedNetworks/seed/issues/1349)) ([d34f2fd](https://github.com/MustardSeedNetworks/seed/commit/d34f2fdb5e9d43b2d351518c9fb830dd5786ac26))
* **bluetooth:** Bluetooth visibility UI (card + full-screen device modal) ([#1520](https://github.com/MustardSeedNetworks/seed/issues/1520)) ([8177448](https://github.com/MustardSeedNetworks/seed/commit/8177448148bc5b3528da09da1663c5055288fe4b))
* **bluetooth:** decode manufacturer ID, GATT services, and BLE appearance ([#1517](https://github.com/MustardSeedNetworks/seed/issues/1517)) ([67b2168](https://github.com/MustardSeedNetworks/seed/commit/67b21682ee6d0757086d2dbe16be67b9947c7781))
* **cli:** example blocks on all commands + help completeness test ([#1273](https://github.com/MustardSeedNetworks/seed/issues/1273)) ([8cadbb1](https://github.com/MustardSeedNetworks/seed/commit/8cadbb109307a2e41755efa591695b8e9285472e))
* **config:** refuse CORS `*` origin at startup ([#1256](https://github.com/MustardSeedNetworks/seed/issues/1256)) ([#1269](https://github.com/MustardSeedNetworks/seed/issues/1269)) ([32cd690](https://github.com/MustardSeedNetworks/seed/commit/32cd690973cb4009f8e7bfbf22b554846d27b6df))
* **config:** separate credential encryption key from JWTSecret (ADR-0015) ([#1549](https://github.com/MustardSeedNetworks/seed/issues/1549)) ([69e19c5](https://github.com/MustardSeedNetworks/seed/commit/69e19c549fbde40559939e2c8b43f58bb781ce18))
* **contract:** code-first contract decision (ADR-0003 amended) + widen DTO coverage ([#1413](https://github.com/MustardSeedNetworks/seed/issues/1413)) ([d8d70ba](https://github.com/MustardSeedNetworks/seed/commit/d8d70ba5785cde926a8c833bc37917497f7aa33e))
* **contract:** widen DTO coverage batch 2 (7 DTOs); flag nested-defs blocker ([#1414](https://github.com/MustardSeedNetworks/seed/issues/1414)) ([35111cb](https://github.com/MustardSeedNetworks/seed/commit/35111cb1678c6eb750c457478ce8c55583924a61))
* **contract:** widen DTO coverage batch 3 (+9 SAP/network/discovery) ([#1416](https://github.com/MustardSeedNetworks/seed/issues/1416)) ([902eb32](https://github.com/MustardSeedNetworks/seed/commit/902eb32b1d2a888054bda65cbea6282d9bcec268))
* **contract:** widen DTO coverage batch 4 (+10 SAP/network settings) ([#1418](https://github.com/MustardSeedNetworks/seed/issues/1418)) ([140beba](https://github.com/MustardSeedNetworks/seed/commit/140beba6e85c50804e9595f2ba040b43637b20be))
* **contract:** widen DTO coverage batch 5 (+22 health-check DTOs) ([#1419](https://github.com/MustardSeedNetworks/seed/issues/1419)) ([b786040](https://github.com/MustardSeedNetworks/seed/commit/b786040e20f2f4e2a1e75e76f591c2cac2e7ebed))
* **contract:** widen DTO coverage batch 6 (+11 iperf/tools/dns/engine) ([#1420](https://github.com/MustardSeedNetworks/seed/issues/1420)) ([40beeda](https://github.com/MustardSeedNetworks/seed/commit/40beeda8271986723fcaa6d9970c746d50a1067e))
* **contract:** widen DTO coverage batch 7 (+16 users/tokens/update/sso/logs) ([#1421](https://github.com/MustardSeedNetworks/seed/issues/1421)) ([b31b585](https://github.com/MustardSeedNetworks/seed/commit/b31b58572ba90c5bff35a5fa6ee5e1cb7f69c62a))
* **contract:** widen DTO coverage batch 8 (+10 survey) — self-contained set complete ([#1422](https://github.com/MustardSeedNetworks/seed/issues/1422)) ([f50d8f6](https://github.com/MustardSeedNetworks/seed/commit/f50d8f6919b6db406c84a0fbf6bac747320639c0))
* **database:** add proven goose schema baseline (ADR-0006, Phase 5b-1) ([#1477](https://github.com/MustardSeedNetworks/seed/issues/1477)) ([f2d41b0](https://github.com/MustardSeedNetworks/seed/commit/f2d41b0aac898f4ef6e3a508efe97f587b9e700f))
* **database:** durable jobs table + repository (ADR-0005, Phase 5c-1) ([#1481](https://github.com/MustardSeedNetworks/seed/issues/1481)) ([86e71b3](https://github.com/MustardSeedNetworks/seed/commit/86e71b3e82699976c1f2ac217e2c07e3b4860f26))
* **database:** swap migration runner to goose (ADR-0006, Phase 5b-2) ([#1478](https://github.com/MustardSeedNetworks/seed/issues/1478)) ([21ee962](https://github.com/MustardSeedNetworks/seed/commit/21ee9625a04f16cb7cfc6cff1c7a2e77cf4d3ea2))
* **db:** drop superseded dns_monitors / ssl_monitors / cert_observations (Stage A1.9) ([#1327](https://github.com/MustardSeedNetworks/seed/issues/1327)) ([0fd3e11](https://github.com/MustardSeedNetworks/seed/commit/0fd3e11c6249be7bf428d84e5b4cdaa08fd0c9f4))
* **discovery:** embed ieee oui registry as single source, drop hardcoded maps ([#1591](https://github.com/MustardSeedNetworks/seed/issues/1591)) ([18cc72b](https://github.com/MustardSeedNetworks/seed/commit/18cc72b7b54adfa27b523d4b4d584a4d2d05118c))
* **discovery:** emit phase-grained scan progress from the engine (P7 S4.2) ([#1501](https://github.com/MustardSeedNetworks/seed/issues/1501)) ([95254e7](https://github.com/MustardSeedNetworks/seed/commit/95254e73711e34e82091343af2084444c027dc12))
* **discovery:** fold port-scan intensity + timing into the engine (P7 S4.1) ([#1500](https://github.com/MustardSeedNetworks/seed/issues/1500)) ([14839df](https://github.com/MustardSeedNetworks/seed/commit/14839df85faa606f94270dfb67c0c2b4c186ad86))
* **engine:** minimal engine interface + lifecycle registry (stage a3.5a) ([#1343](https://github.com/MustardSeedNetworks/seed/issues/1343)) ([7230f08](https://github.com/MustardSeedNetworks/seed/commit/7230f08080f57d9a6f0ffe437fa71a01b3da5005))
* **engine:** optional reporter interface + /engines status surface ([#1389](https://github.com/MustardSeedNetworks/seed/issues/1389)) ([19c117e](https://github.com/MustardSeedNetworks/seed/commit/19c117e6f5cd4fda799f8a43ba1a86735cb53705))
* **forms:** adopt react-hook-form + valibot ([#1201](https://github.com/MustardSeedNetworks/seed/issues/1201)) ([#1209](https://github.com/MustardSeedNetworks/seed/issues/1209)) ([07b6ac2](https://github.com/MustardSeedNetworks/seed/commit/07b6ac22e3e6e5b33acbd8beed2ef73af5505b94))
* **help:** add path/reports/logs sections + route-coverage test ([#1274](https://github.com/MustardSeedNetworks/seed/issues/1274)) ([5fc112f](https://github.com/MustardSeedNetworks/seed/commit/5fc112fb779f503039032bf3e4835b18e4a7605c))
* **i18n:** add errors.license.* keys for tier-gating UI ([#1160](https://github.com/MustardSeedNetworks/seed/issues/1160)) ([7392e31](https://github.com/MustardSeedNetworks/seed/commit/7392e3179538406e62ef95ce25f9cb95a7cd9e2e))
* **i18n:** add per-repo dynamic-prefixes allowlist for check-keys.py ([#1216](https://github.com/MustardSeedNetworks/seed/issues/1216)) ([991c591](https://github.com/MustardSeedNetworks/seed/commit/991c5914c2bee6eb991f83231b5aa3b1551e9eb5))
* **i18n:** add useLocale hook + migrate VulnerabilitySettings plural ([#1200](https://github.com/MustardSeedNetworks/seed/issues/1200)) ([f8ad517](https://github.com/MustardSeedNetworks/seed/commit/f8ad517ab43c6ce7c6bd582dc3cb735ec6f65eeb))
* **i18n:** en/es key parity + DNT compliance test ([#1276](https://github.com/MustardSeedNetworks/seed/issues/1276)) ([7c0dc9f](https://github.com/MustardSeedNetworks/seed/commit/7c0dc9f6fc54a81bded5c26745138099680382bb))
* **i18n:** port shared validator + check-keys + add phase 6 i18n tests ([#1203](https://github.com/MustardSeedNetworks/seed/issues/1203)) ([46379ff](https://github.com/MustardSeedNetworks/seed/commit/46379ffa7d55021d5b4eabec04557e75cd3e59fe))
* **interfaces:** settings ui for multi_interface ([#1210](https://github.com/MustardSeedNetworks/seed/issues/1210)) ([4e6de69](https://github.com/MustardSeedNetworks/seed/commit/4e6de694eb96dbfcf514346af74db12cb86c445d))
* **jobs:** add durable Store seam to the runner (ADR-0005, Phase 5c-2) ([#1482](https://github.com/MustardSeedNetworks/seed/issues/1482)) ([4b2dfdb](https://github.com/MustardSeedNetworks/seed/commit/4b2dfdb95a2435742e3880096d53771bd24e413f))
* **jobs:** durable Idempotency-Key store for POST /jobs (ADR-0005, Phase 5c-4) ([#1484](https://github.com/MustardSeedNetworks/seed/issues/1484)) ([e55f2db](https://github.com/MustardSeedNetworks/seed/commit/e55f2db8a8b18f9afd08e2cbae65fd9755b53066))
* **jobs:** wire durable SQLite store into the runner + boot recovery (ADR-0005, Phase 5c-3) ([#1483](https://github.com/MustardSeedNetworks/seed/issues/1483)) ([8ca9eb9](https://github.com/MustardSeedNetworks/seed/commit/8ca9eb9de6df5f03bae50c2a5a1ce3f252612894))
* **jobs:** wire jobs retention into the maintenance loop (ADR-0005, Phase 5c) ([#1485](https://github.com/MustardSeedNetworks/seed/issues/1485)) ([a2e0593](https://github.com/MustardSeedNetworks/seed/commit/a2e059368869e5fc439e54d60d985218dc7b03bb))
* **license:** add feature-gating framework ([#1153](https://github.com/MustardSeedNetworks/seed/issues/1153)) ([cc6a1fa](https://github.com/MustardSeedNetworks/seed/commit/cc6a1fa9298ff24c17f93e1f4252ce2da863d19a))
* **license:** gate /harvest/export and ReportsPage on export_csv_json (PR-B2) ([#1156](https://github.com/MustardSeedNetworks/seed/issues/1156)) ([a41567a](https://github.com/MustardSeedNetworks/seed/commit/a41567a5eb2c99f1bbad92eb91da86ded2880109))
* **license:** gate /sap/health-checks/anomalies on anomaly_detection (PR-B3) ([#1158](https://github.com/MustardSeedNetworks/seed/issues/1158)) ([dff5269](https://github.com/MustardSeedNetworks/seed/commit/dff5269ea815128b809b2175ebb9845cb9cccce1))
* **license:** gate AirMapper baseline-diff import behind Pro tier (PR-B1) ([#1157](https://github.com/MustardSeedNetworks/seed/issues/1157)) ([05ef48b](https://github.com/MustardSeedNetworks/seed/commit/05ef48b931d46d957231d9fb4957db80084c1c4a))
* **license:** gate path_analysis (Roots) behind Pro tier (PR-B5) ([#1155](https://github.com/MustardSeedNetworks/seed/issues/1155)) ([550f088](https://github.com/MustardSeedNetworks/seed/commit/550f0882923117fa6eae050e4b9d713b6ffacff9))
* **license:** gate shell active-scan endpoints on compliance_advanced (PR-B4) ([#1159](https://github.com/MustardSeedNetworks/seed/issues/1159)) ([e43dab1](https://github.com/MustardSeedNetworks/seed/commit/e43dab17e516f3193862fe0924f652840a5353ed))
* **license:** mirror keygen v2.2.0 — add sso + drop legacy multi_site/starter multi_interface ([#1197](https://github.com/MustardSeedNetworks/seed/issues/1197)) ([726668e](https://github.com/MustardSeedNetworks/seed/commit/726668e19ef0bb6b3ba74ad7b7a32b1f68077ee0))
* **license:** replace forgeable rotor cipher with Ed25519-signed tokens ([#1575](https://github.com/MustardSeedNetworks/seed/issues/1575)) ([bb70f10](https://github.com/MustardSeedNetworks/seed/commit/bb70f10f3d0450c72cc13cd94b6538224ec19ad7))
* **listener:** snmpv2c trap listener (stage a3.5e-2) ([#1348](https://github.com/MustardSeedNetworks/seed/issues/1348)) ([a1d6c5d](https://github.com/MustardSeedNetworks/seed/commit/a1d6c5d534adac4dd0e46652188ffb37f55e98b2))
* **listener:** syslog udp listener + listener_events persistence (stage a3.5e-1) ([#1347](https://github.com/MustardSeedNetworks/seed/issues/1347)) ([a80136d](https://github.com/MustardSeedNetworks/seed/commit/a80136db157a9a3f1120b5a1ddfe5ab932d48f91))
* **netif:** linkmonitor pool for multi_interface fan-out ([#1219](https://github.com/MustardSeedNetworks/seed/issues/1219)) ([b2df3fb](https://github.com/MustardSeedNetworks/seed/commit/b2df3fb53dfa74098a5ac936d70e45db07fe8252))
* **outbox:** transactional outbox relay for durable event delivery (ADR-0017) ([#1562](https://github.com/MustardSeedNetworks/seed/issues/1562)) ([958b6e8](https://github.com/MustardSeedNetworks/seed/commit/958b6e84f55d8cf421a2a34547051ec1fe11845c))
* **path:** unify L2+L3 path discovery into one ordered timeline ([#1436](https://github.com/MustardSeedNetworks/seed/issues/1436)) ([5f070bd](https://github.com/MustardSeedNetworks/seed/commit/5f070bd45e2f48e4c7ef0c7938556cacbbc186e4))
* **platform:** add in-process domain event bus (ADR-0004) ([#1466](https://github.com/MustardSeedNetworks/seed/issues/1466)) ([8831d8f](https://github.com/MustardSeedNetworks/seed/commit/8831d8f12cc769f0f27e74900fd362f77279b7c4))
* **platform:** add unified async job runner core (ADR-0005) ([#1467](https://github.com/MustardSeedNetworks/seed/issues/1467)) ([1194daf](https://github.com/MustardSeedNetworks/seed/commit/1194daffcf823a4d3b743a143fadfd7ff61cce4b))
* **probe:** add eight health-check vertical checkers (ADR-0027 P1) ([#1641](https://github.com/MustardSeedNetworks/seed/issues/1641)) ([99649e5](https://github.com/MustardSeedNetworks/seed/commit/99649e5c55185c3ea511677401edc01a480afb7a))
* **probe:** detect TLS certificate expiry as a probe anomaly ([#1639](https://github.com/MustardSeedNetworks/seed/issues/1639)) ([a93cac5](https://github.com/MustardSeedNetworks/seed/commit/a93cac5fd260315b5fdd6009dcf7f95cfb0cff20))
* **probe:** engine lifecycle - storage + scheduler + RunNow (Stage A1.3b) ([#1325](https://github.com/MustardSeedNetworks/seed/issues/1325)) ([0ed1138](https://github.com/MustardSeedNetworks/seed/commit/0ed113883b274fbb00e467a794086123c06929a6))
* **probe:** enrich HTTP/HTTPS checker with per-phase timings and cert summary (ADR-0027 P3a) ([#1643](https://github.com/MustardSeedNetworks/seed/issues/1643)) ([94c47ab](https://github.com/MustardSeedNetworks/seed/commit/94c47ab9a20b901c8e02d5270a980f218d6f7977))
* **probe:** make the probes table store-of-record for health-check settings (ADR-0027 P2) ([#1642](https://github.com/MustardSeedNetworks/seed/issues/1642)) ([b37fe80](https://github.com/MustardSeedNetworks/seed/commit/b37fe8024b75c2398652c2376d78daeafae67de2))
* **probe:** ping checker via TCP fallback (Stage A1.7 - 1 of N) ([#1328](https://github.com/MustardSeedNetworks/seed/issues/1328)) ([93590dc](https://github.com/MustardSeedNetworks/seed/commit/93590dc1be42295aa6fa6f30e4fa94781eb1c382))
* **probe:** rename health-check transport to /telemetry/probes/* (ADR-0027 P5) ([#1645](https://github.com/MustardSeedNetworks/seed/issues/1645)) ([8296cc2](https://github.com/MustardSeedNetworks/seed/commit/8296cc2a64645ae94cf38859b701da4270d6a873))
* **probe:** run health checks through the probe engine; delete the legacy stack (ADR-0027 P3+P4) ([#1644](https://github.com/MustardSeedNetworks/seed/issues/1644)) ([15bf342](https://github.com/MustardSeedNetworks/seed/commit/15bf3423b4bcb45636578cae5f291d5449d5efd8))
* **probe:** tcp, udp, http, https, rtsp, dicom checkers (Stage A1.7) ([#1329](https://github.com/MustardSeedNetworks/seed/issues/1329)) ([3a15010](https://github.com/MustardSeedNetworks/seed/commit/3a15010d7dd95871b011c8b0051934f851c52613))
* **profiles:** optimistic concurrency via ETag / If-Match (Phase 5) ([#1559](https://github.com/MustardSeedNetworks/seed/issues/1559)) ([558e923](https://github.com/MustardSeedNetworks/seed/commit/558e9239d63fbd9da050f398246fe17ae75cd0dc))
* **profiles:** row_version optimistic-concurrency token (Phase 5 hardening) ([#1561](https://github.com/MustardSeedNetworks/seed/issues/1561)) ([4a1c9d7](https://github.com/MustardSeedNetworks/seed/commit/4a1c9d7be9be9132bf5f3b66258676ad3e4c8407))
* **retention:** unified tier-aware retention engine (Stage A2) ([#1330](https://github.com/MustardSeedNetworks/seed/issues/1330)) ([20fd168](https://github.com/MustardSeedNetworks/seed/commit/20fd168d7267b629b01adb3b7b1af70a06b68491))
* **schema:** publish profile envelope schemas (config as opaque JSON) ([#1465](https://github.com/MustardSeedNetworks/seed/issues/1465)) ([2bd1639](https://github.com/MustardSeedNetworks/seed/commit/2bd16394b2d8db7ffb43c9f580d9caf51ec0ac08))
* **schema:** publish self-contained composer DTO schemas ([#1454](https://github.com/MustardSeedNetworks/seed/issues/1454)) ([902ce46](https://github.com/MustardSeedNetworks/seed/commit/902ce46c90ab934881f2b3f7c358d30604258916))
* **schema:** register config.Config as the code-first Config type (P7 S6.1) ([#1510](https://github.com/MustardSeedNetworks/seed/issues/1510)) ([d9b6008](https://github.com/MustardSeedNetworks/seed/commit/d9b600810c80bdffbc9276d7025cff900f5a4248))
* **schema:** register EngineDiscoveryResponse via the ADR-0008 pure-data exception (P7 S2) ([#1499](https://github.com/MustardSeedNetworks/seed/issues/1499)) ([c8599af](https://github.com/MustardSeedNetworks/seed/commit/c8599af9799014023a63fc8f989bfc7415abc563))
* **schema:** register JobResponse + CreateJobRequest DTOs (P7 S1a) ([#1497](https://github.com/MustardSeedNetworks/seed/issues/1497)) ([49ee599](https://github.com/MustardSeedNetworks/seed/commit/49ee599b674379e08158faa95b9e801f736e153e))
* **seed#1191:** multi_user CRUD + schema hardening + SSO columns ([#1204](https://github.com/MustardSeedNetworks/seed/issues/1204)) ([5c3c6b9](https://github.com/MustardSeedNetworks/seed/commit/5c3c6b9f23060b2e1b29d9f0684ffedc98aa1e37))
* **seed#1192:** multi_interface gate + Ethernet[] / WiFiList[] config ([#1206](https://github.com/MustardSeedNetworks/seed/issues/1206)) ([59fd51d](https://github.com/MustardSeedNetworks/seed/commit/59fd51d6b775c2c74b7c38b34ad41ac9f6b9ff73))
* **seed#1196:** wire multi_client gate on profile-create paths ([#1205](https://github.com/MustardSeedNetworks/seed/issues/1205)) ([2a1b2e7](https://github.com/MustardSeedNetworks/seed/commit/2a1b2e7ae1ab56fa48103abde0406731379e24aa))
* **settings:** optimistic concurrency via ETag / If-Match (Phase 5) ([#1560](https://github.com/MustardSeedNetworks/seed/issues/1560)) ([e15bfb9](https://github.com/MustardSeedNetworks/seed/commit/e15bfb906a74f7d8958f684f4f3909011263918f))
* **snmp:** arp collector (stage a3.5) ([#1338](https://github.com/MustardSeedNetworks/seed/issues/1338)) ([03efa76](https://github.com/MustardSeedNetworks/seed/commit/03efa76199c75f89a72735ef54681b6438c6ade8))
* **snmp:** bgp4_mib peer collector (stage a3.9) ([#1342](https://github.com/MustardSeedNetworks/seed/issues/1342)) ([1af3269](https://github.com/MustardSeedNetworks/seed/commit/1af32694490987e4a5af860a130b26617820aa94))
* **snmp:** cdp neighbor collector (stage a3.4b) ([#1336](https://github.com/MustardSeedNetworks/seed/issues/1336)) ([2ca9a89](https://github.com/MustardSeedNetworks/seed/commit/2ca9a89b61654f30c112801c73e9e6167c80aa4d))
* **snmp:** collector-chain poller scaffold (stage a3.1) ([#1332](https://github.com/MustardSeedNetworks/seed/issues/1332)) ([e740ae0](https://github.com/MustardSeedNetworks/seed/commit/e740ae018061ff2021ce5b7c3ebbb01ba1ffa41e))
* **snmp:** fdb collector (stage a3.6) ([#1339](https://github.com/MustardSeedNetworks/seed/issues/1339)) ([b5092e5](https://github.com/MustardSeedNetworks/seed/commit/b5092e53bfe72f91079873016fd367f281aeb71d))
* **snmp:** fdp neighbor collector via cdp wrapper (stage a3.4c) ([#1337](https://github.com/MustardSeedNetworks/seed/issues/1337)) ([cfcd0d4](https://github.com/MustardSeedNetworks/seed/commit/cfcd0d4943410d8c85e540da35759c412a9d7b7e))
* **snmp:** gosnmp-backed client factory (stage a3.5c) ([#1346](https://github.com/MustardSeedNetworks/seed/issues/1346)) ([970bd2c](https://github.com/MustardSeedNetworks/seed/commit/970bd2c18d05360624558e05b359e1d2448194dc))
* **snmp:** host_resources collector (stage a3.8) ([#1341](https://github.com/MustardSeedNetworks/seed/issues/1341)) ([7ae707f](https://github.com/MustardSeedNetworks/seed/commit/7ae707fc45285ce8d699ee6ac0c191dd4b04adad))
* **snmp:** if_table collector (stage a3.3) ([#1334](https://github.com/MustardSeedNetworks/seed/issues/1334)) ([d361c53](https://github.com/MustardSeedNetworks/seed/commit/d361c53060ce42e11595b9faa7bc4f7155f37e3d))
* **snmp:** lldp neighbor collector (stage a3.4) ([#1335](https://github.com/MustardSeedNetworks/seed/issues/1335)) ([8ed4f01](https://github.com/MustardSeedNetworks/seed/commit/8ed4f0193452d6fc864b1ddefb615a981016c04e))
* **snmp:** orchestrator + observation persistence (stage a3.5b) ([#1344](https://github.com/MustardSeedNetworks/seed/issues/1344)) ([a6c7cf1](https://github.com/MustardSeedNetworks/seed/commit/a6c7cf1854279428a24321b977aaacc0584cdd15))
* **snmp:** routing collector (stage a3.7) ([#1340](https://github.com/MustardSeedNetworks/seed/issues/1340)) ([129e105](https://github.com/MustardSeedNetworks/seed/commit/129e105a4b9a3d7c98da8db700997d206bb2b201))
* **snmp:** sys_info collector (stage a3.2) ([#1333](https://github.com/MustardSeedNetworks/seed/issues/1333)) ([7acf498](https://github.com/MustardSeedNetworks/seed/commit/7acf4988f27e72fe46d0ed3dac26fbd4fc8a93db))
* **sso:** gate settings PUT and sync IdP users on callback ([#1207](https://github.com/MustardSeedNetworks/seed/issues/1207)) ([2427d4c](https://github.com/MustardSeedNetworks/seed/commit/2427d4c27faf7d67e0a63ffd3d6ed2f744e19190))
* **sso:** settings ui for provider admin ([#1213](https://github.com/MustardSeedNetworks/seed/issues/1213)) ([c586f2f](https://github.com/MustardSeedNetworks/seed/commit/c586f2ff8c176e904097b4f0ccdd07780bba2583))
* **topology:** arp reconciler + ip/mac bindings (stage a4.4) ([#1353](https://github.com/MustardSeedNetworks/seed/issues/1353)) ([4349f3d](https://github.com/MustardSeedNetworks/seed/commit/4349f3d0017c7b0c6b76ae847ab7709815d6c01b))
* **topology:** edge reconciler upserts topology_links (stage a4.3) ([#1352](https://github.com/MustardSeedNetworks/seed/issues/1352)) ([fde7075](https://github.com/MustardSeedNetworks/seed/commit/fde70751e0311de0b7a109c9ff7e7380d134ada8))
* **topology:** if_table reconciler attaches interfaces to nodes (stage a4.2) ([#1351](https://github.com/MustardSeedNetworks/seed/issues/1351)) ([4c045b7](https://github.com/MustardSeedNetworks/seed/commit/4c045b7bfaa4444cdd05e34aa9f7ddb110b31302))
* **topology:** sys_info reconciler upserts topology_nodes (stage a4.1) ([#1350](https://github.com/MustardSeedNetworks/seed/issues/1350)) ([5d1b8df](https://github.com/MustardSeedNetworks/seed/commit/5d1b8df76a622dac647cfea7166157a28ef33819))
* **ui:** add jobs client + job event stream hook (P7 S1b) ([#1498](https://github.com/MustardSeedNetworks/seed/issues/1498)) ([9937a20](https://github.com/MustardSeedNetworks/seed/commit/9937a2037e9e9e48d5b83f496616d450179b2668))
* **ui:** add RequireRole/RequireAdmin gate + hide user mgmt from non-admins ([#1254](https://github.com/MustardSeedNetworks/seed/issues/1254)) ([#1586](https://github.com/MustardSeedNetworks/seed/issues/1586)) ([0ee5694](https://github.com/MustardSeedNetworks/seed/commit/0ee569495c9e1ea2efbd41a5c6b7ff3207d24cde))
* **ui:** add useEnginePhase hook tracking the current scan phase (P7 S3.2a) ([#1504](https://github.com/MustardSeedNetworks/seed/issues/1504)) ([79aca7e](https://github.com/MustardSeedNetworks/seed/commit/79aca7e49f157b93bb39933a43836f3396d7f653))
* **ui:** add useEngineScan hook driving discovery via the jobs spine (P7 S3.1) ([#1503](https://github.com/MustardSeedNetworks/seed/issues/1503)) ([83ea33a](https://github.com/MustardSeedNetworks/seed/commit/83ea33a5a8d4c221bb0b57c1343ef29fa183cdb3))
* **ui:** alert-rules editor page ([#1397](https://github.com/MustardSeedNetworks/seed/issues/1397)) ([af4f85c](https://github.com/MustardSeedNetworks/seed/commit/af4f85c610e0e721ebdcc5e1d87be6499b6552f3))
* **ui:** alerts page — list + ack + resolve (stage a5.7) ([#1363](https://github.com/MustardSeedNetworks/seed/issues/1363)) ([6e2d3e7](https://github.com/MustardSeedNetworks/seed/commit/6e2d3e70774d9ab874b5eade3d4c9663ca8ec448))
* **ui:** converge settings drawer shell — focus trap + slide-in (Phase 3c) ([#1236](https://github.com/MustardSeedNetworks/seed/issues/1236)) ([50da4e0](https://github.com/MustardSeedNetworks/seed/commit/50da4e0ae736920786b4193a755161f5d115f131))
* **ui:** converge Tooltip to the shared text/side design (Phase 3a) ([#1235](https://github.com/MustardSeedNetworks/seed/issues/1235)) ([f04b9c4](https://github.com/MustardSeedNetworks/seed/commit/f04b9c4cfe1610559e60806623b7db980691bf39))
* **ui:** establish semantic design-token foundation ([#1246](https://github.com/MustardSeedNetworks/seed/issues/1246)) ([49013de](https://github.com/MustardSeedNetworks/seed/commit/49013de44b56ee8bd161035b6d21edca5aef6e89))
* **ui:** migrate discovery card onto the engine-scan job (P7 S3.2b) ([#1505](https://github.com/MustardSeedNetworks/seed/issues/1505)) ([cbd634b](https://github.com/MustardSeedNetworks/seed/commit/cbd634b631200d8869dd4b837f68cb66a0258e93))
* **ui:** per-item module accent colour in the sidebar (M1 follow-up) ([#1682](https://github.com/MustardSeedNetworks/seed/issues/1682)) ([2aa1f1c](https://github.com/MustardSeedNetworks/seed/commit/2aa1f1c730fd9da38315f6417dff246eee0d9558))
* **ui:** polling targets crud page (stage a5.5) ([#1361](https://github.com/MustardSeedNetworks/seed/issues/1361)) ([c3734af](https://github.com/MustardSeedNetworks/seed/commit/c3734af7cd8aa1228707f04ca8f42c92dbb90eb0))
* **ui:** role-based write gating with RoleContext + WriteGate ([#1254](https://github.com/MustardSeedNetworks/seed/issues/1254)) ([#1267](https://github.com/MustardSeedNetworks/seed/issues/1267)) ([04a4b35](https://github.com/MustardSeedNetworks/seed/commit/04a4b35c311710d5008627181f541c940701c933))
* **ui:** sync canonical shell from stem (Phase 1) ([#1222](https://github.com/MustardSeedNetworks/seed/issues/1222)) ([271f5f4](https://github.com/MustardSeedNetworks/seed/commit/271f5f4068a77f99998575f5d727bfbf45a47f44))
* **ui:** topology page — nodes list + node detail (stage a5.6) ([#1362](https://github.com/MustardSeedNetworks/seed/issues/1362)) ([55de802](https://github.com/MustardSeedNetworks/seed/commit/55de80281393a59a1defd4e2077f8eb2d4a36904))
* **ui:** wrap SettingsDrawer in ReadOnlyView for viewer role ([#1254](https://github.com/MustardSeedNetworks/seed/issues/1254) follow-up) ([#1270](https://github.com/MustardSeedNetworks/seed/issues/1270)) ([2aa3b6d](https://github.com/MustardSeedNetworks/seed/commit/2aa3b6d97d304e544bf745fabbdc371d78f24eb0))
* **users:** settings ui for multi_user crud ([#1208](https://github.com/MustardSeedNetworks/seed/issues/1208)) ([2e3af3d](https://github.com/MustardSeedNetworks/seed/commit/2e3af3d464aae6d26fec0ddfd9eb4d675658c701))
* V1.0 unified architecture foundation (Stage A0 + A1.1-A1.5) ([#1323](https://github.com/MustardSeedNetworks/seed/issues/1323)) ([6004b02](https://github.com/MustardSeedNetworks/seed/commit/6004b02d3e1ae4e8237014206151259c5de83ea0))
* **wifi:** 802.11 decoder + airspace model foundation (W1+W2) ([#1526](https://github.com/MustardSeedNetworks/seed/issues/1526)) ([6245b89](https://github.com/MustardSeedNetworks/seed/commit/6245b89de14d3aea7b48cd175fb76be1be3ced0c))
* **wifi:** add deauth/disassoc-flood anomaly rule (w4e) ([#1544](https://github.com/MustardSeedNetworks/seed/issues/1544)) ([ff4ee00](https://github.com/MustardSeedNetworks/seed/commit/ff4ee0028cedfe3ce2f90f2583e787650682fe6e))
* **wifi:** add rogue-ap-on-lan cross-reference rule (w7) ([#1545](https://github.com/MustardSeedNetworks/seed/issues/1545)) ([acf6814](https://github.com/MustardSeedNetworks/seed/commit/acf68142d4c060d20c8d7764188a7d7d2770b28f))
* **wifi:** airspace tree + anomaly stream UI (W6) ([#1539](https://github.com/MustardSeedNetworks/seed/issues/1539)) ([5535585](https://github.com/MustardSeedNetworks/seed/commit/5535585104111e880772782a5dcc03385416561d))
* **wifi:** airspace visibility service (W5a) ([#1533](https://github.com/MustardSeedNetworks/seed/issues/1533)) ([691f644](https://github.com/MustardSeedNetworks/seed/commit/691f6446667c8c949253db102aa8e524421c11a8))
* **wifi:** anomaly catalog + airspace rules (W4b) ([#1532](https://github.com/MustardSeedNetworks/seed/issues/1532)) ([66e0a0f](https://github.com/MustardSeedNetworks/seed/commit/66e0a0fb365bfb88043c6941c405e23f3fe5be6d))
* **wifi:** bss-load + channel-width anomaly rules (W4d) ([#1540](https://github.com/MustardSeedNetworks/seed/issues/1540)) ([2b8d729](https://github.com/MustardSeedNetworks/seed/commit/2b8d72982ffe1b47a648c7d43f792e367e0cf910))
* **wifi:** four buildable-now anomaly rules (W4c) ([#1535](https://github.com/MustardSeedNetworks/seed/issues/1535)) ([988147f](https://github.com/MustardSeedNetworks/seed/commit/988147f4a44b00b06e96ce3fe91347d3af658e0f))
* **wifi:** monitor-mode auto-enablement (W3 follow-up) ([#1538](https://github.com/MustardSeedNetworks/seed/issues/1538)) ([996bc66](https://github.com/MustardSeedNetworks/seed/commit/996bc66806a226aed6417ea8e688eb5555a2bbd6))
* **wifi:** monitor-mode capture producer (W3) ([#1536](https://github.com/MustardSeedNetworks/seed/issues/1536)) ([25f6ea7](https://github.com/MustardSeedNetworks/seed/commit/25f6ea763d316feac4e3c41590de773bf0f4071d))
* **wifi:** pro-gated airspace + anomaly read API (W5b) ([#1534](https://github.com/MustardSeedNetworks/seed/issues/1534)) ([05a5bbf](https://github.com/MustardSeedNetworks/seed/commit/05a5bbfdb787cb055935ebcf4c91f2714e97dbf3))
* **wifi:** regulatory-violation rule (802.11d, 2.4 GHz) ([#1537](https://github.com/MustardSeedNetworks/seed/issues/1537)) ([336a0fa](https://github.com/MustardSeedNetworks/seed/commit/336a0fa3a73f617e6824fa8d8dc1586ddae3f004))
* **wifi:** run the anomaly engine over wi-fi survey samples ([#1543](https://github.com/MustardSeedNetworks/seed/issues/1543)) ([dcee9c8](https://github.com/MustardSeedNetworks/seed/commit/dcee9c821470377c605cd46752c3f2b97fc78851))


### Bug Fixes

* **api:** require operator role on persistent-write routes ([#1631](https://github.com/MustardSeedNetworks/seed/issues/1631)) ([fc7e3f5](https://github.com/MustardSeedNetworks/seed/commit/fc7e3f5e2bb3d6af97652e74f45198c2509546ae))
* **auth:** stop a late mount /status probe from clobbering a completed login ([#1598](https://github.com/MustardSeedNetworks/seed/issues/1598)) ([cc43f4a](https://github.com/MustardSeedNetworks/seed/commit/cc43f4a86933502bcaa71a1eedb40be194f1761b))
* **build:** honest quality gates — propagate exit codes, fix hidden lint/race findings ([#1723](https://github.com/MustardSeedNetworks/seed/issues/1723)) ([474fcaf](https://github.com/MustardSeedNetworks/seed/commit/474fcafc4a5d974981dd6392035db2f89e67dc65))
* **config:** unify on-disk config format to JSON (seed.json) ([#1528](https://github.com/MustardSeedNetworks/seed/issues/1528)) ([3663f25](https://github.com/MustardSeedNetworks/seed/commit/3663f25090d7801d568bcf8c6e18787902c7dc2f))
* **contract:** gen-types handles nested-type DTOs (unblocks bulk rollout) ([#1415](https://github.com/MustardSeedNetworks/seed/issues/1415)) ([323e0fd](https://github.com/MustardSeedNetworks/seed/commit/323e0fd3f34f4b1697f85079bc9ab78b68cd8e18))
* **database:** de-collide anomaly census test fixtures (flaky) ([#1670](https://github.com/MustardSeedNetworks/seed/issues/1670)) ([c6414cd](https://github.com/MustardSeedNetworks/seed/commit/c6414cd709511719595dce59560ccca8cffddd7b))
* **database:** enforce owner-only (0600) permissions on the database file ([#1546](https://github.com/MustardSeedNetworks/seed/issues/1546)) ([1f4c989](https://github.com/MustardSeedNetworks/seed/commit/1f4c9892511978ff0a87196fc02e5480ce78e1b6))
* **deploy:** do not auto-open the firewall on install; require opt-in ([#1529](https://github.com/MustardSeedNetworks/seed/issues/1529)) ([437cb00](https://github.com/MustardSeedNetworks/seed/commit/437cb0066ce1e69992e9e786975deddc0a7c1d4e))
* **e2e,test:** repair v1-API URL drift + EventSource polyfill ([#1146](https://github.com/MustardSeedNetworks/seed/issues/1146)) ([972f1e3](https://github.com/MustardSeedNetworks/seed/commit/972f1e3fec89e74ed1dabd16eeb7fc214ec8b478))
* **e2e:** add header-logout testid + retire SVG class fallback in auth-complete ([#1177](https://github.com/MustardSeedNetworks/seed/issues/1177)) ([1a6c9ef](https://github.com/MustardSeedNetworks/seed/commit/1a6c9ef729dd5e3ecfeb44b0cffc9ed1b3fb2701))
* **e2e:** bulk-replace brittle heading regexes with getByTestId ([#1162](https://github.com/MustardSeedNetworks/seed/issues/1162)) ([22f9c06](https://github.com/MustardSeedNetworks/seed/commit/22f9c067623f14036b90f2a24704456ec9efbb74))
* **e2e:** de-flake gateway IPv6/IPv4 test on WebKit ([#1518](https://github.com/MustardSeedNetworks/seed/issues/1518)) ([2a4029e](https://github.com/MustardSeedNetworks/seed/commit/2a4029e682897096dc26aa77deab74bcde856bb0))
* **e2e:** drop .or() in 401 test - strict-mode violation when both render ([#1322](https://github.com/MustardSeedNetworks/seed/issues/1322)) ([d00719b](https://github.com/MustardSeedNetworks/seed/commit/d00719b357740e719e3643ed679426d0b571d44e))
* **e2e:** drop top-level theme-toggle smoke test from seed ([#1297](https://github.com/MustardSeedNetworks/seed/issues/1297)) ([f4d44ea](https://github.com/MustardSeedNetworks/seed/commit/f4d44ea25b55571f06e33d758cab00279a0f4b14))
* **e2e:** isolate responsive logout tests so they don't poison shared storageState ([#1176](https://github.com/MustardSeedNetworks/seed/issues/1176)) ([935f318](https://github.com/MustardSeedNetworks/seed/commit/935f318a96add5823e80e275088412d9e4a2c51d))
* **e2e:** mock /api/v1/sap/gateway + add NetworkPage help + race-free FAB keyboard test ([#1321](https://github.com/MustardSeedNetworks/seed/issues/1321)) ([3443d99](https://github.com/MustardSeedNetworks/seed/commit/3443d9974481f6309ddd1f92f91a263e188692f2))
* **e2e:** override storageState for 4 login-form error-scenarios ([#1316](https://github.com/MustardSeedNetworks/seed/issues/1316)) ([26451bb](https://github.com/MustardSeedNetworks/seed/commit/26451bbed33f5121d6dc2311cfb4948f35bf5373))
* **e2e:** remove garbage JS in theme-and-help.spec.ts (closes [#1169](https://github.com/MustardSeedNetworks/seed/issues/1169)) ([#1171](https://github.com/MustardSeedNetworks/seed/issues/1171)) ([7cd0d74](https://github.com/MustardSeedNetworks/seed/commit/7cd0d74ca7910fe3e078583cb0b7eead63fe3ee3))
* **e2e:** replace brittle text regexes with stable id selectors (Category B) ([#1174](https://github.com/MustardSeedNetworks/seed/issues/1174)) ([879ee93](https://github.com/MustardSeedNetworks/seed/commit/879ee93fd7fef910620307b9d2526a37e533dc48))
* **e2e:** replace per-page H1 heading regexes with getByTestId (Category C) ([#1173](https://github.com/MustardSeedNetworks/seed/issues/1173)) ([484f6a4](https://github.com/MustardSeedNetworks/seed/commit/484f6a49c6d786d2099aa50afc2ee847e23647ad))
* **e2e:** replace remaining /login/ heading regex in auth.spec.ts ([#1163](https://github.com/MustardSeedNetworks/seed/issues/1163)) ([e2e9af4](https://github.com/MustardSeedNetworks/seed/commit/e2e9af4d0adb5c26400ccaf7584471bafa590e2b))
* **e2e:** replace remaining settings-drawer text regexes with testid ([#1179](https://github.com/MustardSeedNetworks/seed/issues/1179)) ([bb36015](https://github.com/MustardSeedNetworks/seed/commit/bb36015816d9e410609b1fb12f2999b7a46ff5ff))
* **e2e:** repoint seed specs to sidebar Settings/Help after Phase 2 ([#1231](https://github.com/MustardSeedNetworks/seed/issues/1231)) ([1c4299d](https://github.com/MustardSeedNetworks/seed/commit/1c4299d8c75353c584f282df9b027309bbe4d2de))
* **e2e:** rewrite global-setup to run login in a single chromium context ([#1172](https://github.com/MustardSeedNetworks/seed/issues/1172)) ([385220c](https://github.com/MustardSeedNetworks/seed/commit/385220cc6bd90f0619f1624fb1d43dd93b1773d6))
* **e2e:** rewrite system-theme test with colorScheme emulation (real assertion) ([#1189](https://github.com/MustardSeedNetworks/seed/issues/1189)) ([6dc2c80](https://github.com/MustardSeedNetworks/seed/commit/6dc2c80c67330db25d820142e7b6f39e0fd1515d))
* **e2e:** route gateway + dashboard card tests to the right pages ([#1315](https://github.com/MustardSeedNetworks/seed/issues/1315)) ([0484ce2](https://github.com/MustardSeedNetworks/seed/commit/0484ce2655684ae6e88cf612fee81b0b58bfebaf))
* **e2e:** sync FAB tests on data-running attribute, not animate-spin (Category D) ([#1175](https://github.com/MustardSeedNetworks/seed/issues/1175)) ([e939137](https://github.com/MustardSeedNetworks/seed/commit/e9391370833c5267dddc8e6b3bf3a3991818bb43))
* **e2e:** use #profile-modal-title id for profile-management modal assertion ([#1178](https://github.com/MustardSeedNetworks/seed/issues/1178)) ([e7fec8d](https://github.com/MustardSeedNetworks/seed/commit/e7fec8d734cd3a3ccc7247f4b050928af28889be))
* **e2e:** use data-testid for auth login + page header selectors ([#1161](https://github.com/MustardSeedNetworks/seed/issues/1161)) ([f6a0848](https://github.com/MustardSeedNetworks/seed/commit/f6a0848a48cdae0a6d5a28f55f04290cc3972c50))
* **help-modal:** add esc handler + testid; fix e2e selectors ([#1228](https://github.com/MustardSeedNetworks/seed/issues/1228)) ([e1a74a5](https://github.com/MustardSeedNetworks/seed/commit/e1a74a536206bee7ec5ad3d929fd84387aeeaa26))
* **help:** add HelpDrawer sections for alerts, polling-targets, topology ([#1425](https://github.com/MustardSeedNetworks/seed/issues/1425)) ([758f485](https://github.com/MustardSeedNetworks/seed/commit/758f4857de6d36db7fd3af5b6e5fc7c6aa4d74af))
* **i18n:** replace banned 'open source' with 'source-available' per CLAUDE.md ([#1184](https://github.com/MustardSeedNetworks/seed/issues/1184)) ([ac207b3](https://github.com/MustardSeedNetworks/seed/commit/ac207b3ced7c666f7c4293256505e70dbe0868f8))
* **i18n:** resolve 329 t() calls referencing missing EN locale keys ([#1211](https://github.com/MustardSeedNetworks/seed/issues/1211)) ([3502972](https://github.com/MustardSeedNetworks/seed/commit/3502972c501803da7adee56a74833abb9279d279))
* **i18n:** update document.lang on locale change for a11y ([#1186](https://github.com/MustardSeedNetworks/seed/issues/1186)) ([c357405](https://github.com/MustardSeedNetworks/seed/commit/c3574055da426d1b55244c23c69a59385614daa8))
* **license:** add RWMutex to Manager for safe concurrent access ([#1152](https://github.com/MustardSeedNetworks/seed/issues/1152)) ([810cfd9](https://github.com/MustardSeedNetworks/seed/commit/810cfd9ead9d4d13b17e1a43909f4e5798f0bfcc))
* **license:** memoize device fingerprint to stop spurious invalidation ([#1523](https://github.com/MustardSeedNetworks/seed/issues/1523)) ([50aabc8](https://github.com/MustardSeedNetworks/seed/commit/50aabc896da33b9603cc13f9e2fb2533fe767981))
* **probe:** seed factory health-check targets on first run ([#1646](https://github.com/MustardSeedNetworks/seed/issues/1646)) ([4283b6e](https://github.com/MustardSeedNetworks/seed/commit/4283b6e228851c4e201db7799c556be1c4de49a1))
* **scripts:** clean up all shellcheck warnings + pin severity=warning ([#1144](https://github.com/MustardSeedNetworks/seed/issues/1144)) ([0be82a4](https://github.com/MustardSeedNetworks/seed/commit/0be82a4e80f9f9683debf69563e5baea7a0ab500))
* **security:** rate-limit /auth/refresh ([#1224](https://github.com/MustardSeedNetworks/seed/issues/1224)) ([#1243](https://github.com/MustardSeedNetworks/seed/issues/1243)) ([641b79d](https://github.com/MustardSeedNetworks/seed/commit/641b79dd4e9f73a956cd01033c5c62414ae156ed))
* **security:** resolve CodeQL alerts (allocation caps, TLS inspect, secure RNG) ([#1728](https://github.com/MustardSeedNetworks/seed/issues/1728)) ([2a39e22](https://github.com/MustardSeedNetworks/seed/commit/2a39e22a6ae93d6e00843689e9bd1cdd4d887092))
* **test:** serialize snmptrap tests to avoid upstream gosnmp race ([#1388](https://github.com/MustardSeedNetworks/seed/issues/1388)) ([6280df4](https://github.com/MustardSeedNetworks/seed/commit/6280df4ca4d8fde3a33043b839e8f722da0d1ab5))
* **ui:** Add data-testid card + update e2e selector (kill last pre-existing E2E flake) ([#1154](https://github.com/MustardSeedNetworks/seed/issues/1154)) ([e5293dc](https://github.com/MustardSeedNetworks/seed/commit/e5293dcd871907ca3b9a4f3c25fca640a88cdbb2))
* **ui:** bring AlertsPage onto semantic design tokens (P7 S0) ([#1492](https://github.com/MustardSeedNetworks/seed/issues/1492)) ([5826432](https://github.com/MustardSeedNetworks/seed/commit/5826432c45cd61557657fded5e8e87889ba08b19))
* **ui:** bring PollingTargetsPage onto semantic design tokens (P7 S0) ([#1493](https://github.com/MustardSeedNetworks/seed/issues/1493)) ([a295e3e](https://github.com/MustardSeedNetworks/seed/commit/a295e3e8f17ab3d76bf898a4352200e3d1ec3475))
* **ui:** bring TopologyPage onto semantic design tokens (P7 S0) ([#1491](https://github.com/MustardSeedNetworks/seed/issues/1491)) ([36e61e5](https://github.com/MustardSeedNetworks/seed/commit/36e61e5b6a801d545627e7d2bc57dc38ea482227))
* **ui:** close SEED_UI_ARCH_PLAN D-batch — distinct brand green (L1) + profile entry points (VL1) + on-brand AA (VL2) ([#1680](https://github.com/MustardSeedNetworks/seed/issues/1680)) ([af1e7d1](https://github.com/MustardSeedNetworks/seed/commit/af1e7d1496b965f3c507df7fa9cd6c8af3d7b35e))
* **ui:** fix stale brand green in canvas/PDF; wire canvas markers to tokens ([#1249](https://github.com/MustardSeedNetworks/seed/issues/1249)) ([055c923](https://github.com/MustardSeedNetworks/seed/commit/055c9237d0d9aa7901672852defca1ce1c4a589d))
* **ui:** logout synchronously clears legacy localStorage keys ([#1317](https://github.com/MustardSeedNetworks/seed/issues/1317)) ([7233b8c](https://github.com/MustardSeedNetworks/seed/commit/7233b8c5d6ba2a6aec1a0c601f6affc19f835291))
* **ui:** re-sync shell from stem — sidebar shows the product name ([#1233](https://github.com/MustardSeedNetworks/seed/issues/1233)) ([2a4641b](https://github.com/MustardSeedNetworks/seed/commit/2a4641b367ccf17e38c57d8e67ed28f01dca054f))
* **ui:** re-sync shell from stem to pull page-header-title testid ([#1230](https://github.com/MustardSeedNetworks/seed/issues/1230)) ([7092857](https://github.com/MustardSeedNetworks/seed/commit/7092857d3c7f20eec93300628d7bf847fe91af3e))
* **ui:** rename customer-facing 'Wi-Fi Planning Mode' to 'Wi-Fi Survey Mode' (l3) ([#1569](https://github.com/MustardSeedNetworks/seed/issues/1569)) ([bad996e](https://github.com/MustardSeedNetworks/seed/commit/bad996e1e45aa13004fa3d2f64de55db09eae992))
* **ui:** repair token-discipline guard and close remaining color leaks ([#1251](https://github.com/MustardSeedNetworks/seed/issues/1251)) ([6dd96c0](https://github.com/MustardSeedNetworks/seed/commit/6dd96c0c55a7f1c02cb460a6d9db08bca4cc6c7b))
* **ui:** replace broken help modal with data-driven help drawer ([#43](https://github.com/MustardSeedNetworks/seed/issues/43)) ([#1239](https://github.com/MustardSeedNetworks/seed/issues/1239)) ([11384f3](https://github.com/MustardSeedNetworks/seed/commit/11384f3ad2aa3a3bf73065d5648e45300bb0686e))
* **ui:** replace more undefined color tokens ([#1263](https://github.com/MustardSeedNetworks/seed/issues/1263)) ([7e9cc0e](https://github.com/MustardSeedNetworks/seed/commit/7e9cc0edffcb13244be23c28a37e84b56a3f38ab))
* **ui:** replace undefined bg-surface-secondary token in SLA card ([#1253](https://github.com/MustardSeedNetworks/seed/issues/1253)) ([5d4a922](https://github.com/MustardSeedNetworks/seed/commit/5d4a9228c80546501eadcd678869721a99fd524d))
* **ui:** replace undefined hover:bg-brand-primary-hover token ([#1262](https://github.com/MustardSeedNetworks/seed/issues/1262)) ([19dc373](https://github.com/MustardSeedNetworks/seed/commit/19dc373ca593b26399e83aa82b68b01ad938c28e))
* **ui:** settings drawer focus trap — drop stopPropagation that defeated it ([#1240](https://github.com/MustardSeedNetworks/seed/issues/1240)) ([41c2cbd](https://github.com/MustardSeedNetworks/seed/commit/41c2cbd6498cb98118af85537d20fa18c2e10e0c))
* **ui:** stop the FAB presenting a partial run as complete (c2) ([#1568](https://github.com/MustardSeedNetworks/seed/issues/1568)) ([07cecb7](https://github.com/MustardSeedNetworks/seed/commit/07cecb7411a16a3596139ba8935ba8f801a480f1))
* **ui:** suppress node dep0205 build warning ([e3dadd7](https://github.com/MustardSeedNetworks/seed/commit/e3dadd74db4be15a8228a5129e0a8d7c535e04df))
* **ui:** surface NMS pages in the sidebar + guard nav/route parity (h3) ([#1565](https://github.com/MustardSeedNetworks/seed/issues/1565)) ([c02d9a2](https://github.com/MustardSeedNetworks/seed/commit/c02d9a2637a3c3276d9bc1947a36a8427192b960))
* **ui:** unblock frontend gate (@storybook/react devDep) + repair reports-page e2e ([#1566](https://github.com/MustardSeedNetworks/seed/issues/1566)) ([9dfe217](https://github.com/MustardSeedNetworks/seed/commit/9dfe21748e5e24f8385137d1442fcad5b310f772))
* **ui:** users settings TS error blocking CI strict tsc check ([#1229](https://github.com/MustardSeedNetworks/seed/issues/1229)) ([a0b5ced](https://github.com/MustardSeedNetworks/seed/commit/a0b5ced1aa69fef87e33c411783b140ca2a59d37))


### Performance Improvements

* **ui:** split vendor chunks, add modern build target + analyzer ([#1599](https://github.com/MustardSeedNetworks/seed/issues/1599)) ([f451a70](https://github.com/MustardSeedNetworks/seed/commit/f451a70af38814f805ed97f7dc6846887fb3f723))


### Code Refactoring

* **alerts:** relocate Alert/Rule/ListenerEvent rows to domain pkgs, make persistence-free (WS-B) ([#1676](https://github.com/MustardSeedNetworks/seed/issues/1676)) ([0323857](https://github.com/MustardSeedNetworks/seed/commit/0323857e9d56274430e766e76e3790415ed93b4a))
* **anomaly:** converge producers onto one server-owned engine (ADR-0029 P2+P3) ([#1652](https://github.com/MustardSeedNetworks/seed/issues/1652)) ([58007b4](https://github.com/MustardSeedNetworks/seed/commit/58007b4c36b3bbb011712901f52ed178b2aac6c8))
* **anomaly:** delete bespoke health detector, read unified store (ADR-0021 phase 4) ([#1633](https://github.com/MustardSeedNetworks/seed/issues/1633)) ([438e3d1](https://github.com/MustardSeedNetworks/seed/commit/438e3d1b7dbb8256ce2cf31c60fde2485d9ca627))
* **anomaly:** source on detection + source-scoped prune (ADR-0029 P1) ([#1651](https://github.com/MustardSeedNetworks/seed/issues/1651)) ([21dc576](https://github.com/MustardSeedNetworks/seed/commit/21dc576d5cdc573ce64128230615175278bff469))
* **api,config:** remove HTTP→HTTPS redirector — HTTPS-only ([#1277](https://github.com/MustardSeedNetworks/seed/issues/1277)) ([ab9d4f3](https://github.com/MustardSeedNetworks/seed/commit/ab9d4f3a59397b90db145b593b7ea1b0351b526c))
* **api:** add flat transport mirrors for 4 domain-nested DTOs ([#1461](https://github.com/MustardSeedNetworks/seed/issues/1461)) ([de7244e](https://github.com/MustardSeedNetworks/seed/commit/de7244ef1644ebf59435bf61f1fdb3516651fc7e))
* **api:** add flat transport mirrors for the Bluetooth DTOs ([#1462](https://github.com/MustardSeedNetworks/seed/issues/1462)) ([6258793](https://github.com/MustardSeedNetworks/seed/commit/62587937a8cd2022af9152f01e2c01543826442c))
* **api:** add flat transport mirrors for the Wi-Fi discovery DTOs ([#1463](https://github.com/MustardSeedNetworks/seed/issues/1463)) ([d2491ea](https://github.com/MustardSeedNetworks/seed/commit/d2491ea3fbcead79466f0191ad1dfbc25865a38e))
* **api:** camelCase the bluetooth DTO JSON tags (P8.2 pilot, ADR-0010) ([#1516](https://github.com/MustardSeedNetworks/seed/issues/1516)) ([962af1c](https://github.com/MustardSeedNetworks/seed/commit/962af1c52471239d1b616f9234f4ef9e5862dfc5))
* **api:** camelcase the logs, profiles, and config-version apis (no grandfathering) ([#1606](https://github.com/MustardSeedNetworks/seed/issues/1606)) ([865fc78](https://github.com/MustardSeedNetworks/seed/commit/865fc78f29faa791ec92a20510a803f67a1a9c2f))
* **api:** camelcase the mfa + auth-login apis (no grandfathering) ([#1607](https://github.com/MustardSeedNetworks/seed/issues/1607)) ([bac77f5](https://github.com/MustardSeedNetworks/seed/commit/bac77f5c947b772755fb373b79aea948dcd21462))
* **api:** clean-hexagonal alerts retrofit (ADR-0020) ([#1612](https://github.com/MustardSeedNetworks/seed/issues/1612)) ([412e2b9](https://github.com/MustardSeedNetworks/seed/commit/412e2b984f715a861dd992b5bc99ea551235b4cc))
* **api:** clean-hexagonal discovery retrofit (ADR-0020) ([#1616](https://github.com/MustardSeedNetworks/seed/issues/1616)) ([6d0c035](https://github.com/MustardSeedNetworks/seed/commit/6d0c0352bfc159ade52df7b2a2c19244e6864cb7))
* **api:** clean-hexagonal health-monitoring retrofit (ADR-0020) ([#1618](https://github.com/MustardSeedNetworks/seed/issues/1618)) ([4678697](https://github.com/MustardSeedNetworks/seed/commit/46786970f84b34681749630cd53373144ead5258))
* **api:** clean-hexagonal network exemplar + ADR-0020 ([#1611](https://github.com/MustardSeedNetworks/seed/issues/1611)) ([dbaf8dc](https://github.com/MustardSeedNetworks/seed/commit/dbaf8dcac55b6805b00fa5695293ef8bac1005f4))
* **api:** clean-hexagonal profiles retrofit (ADR-0020) ([#1614](https://github.com/MustardSeedNetworks/seed/issues/1614)) ([b5516b2](https://github.com/MustardSeedNetworks/seed/commit/b5516b2267fce5a8a8508ea9a6059c4b3c62767b))
* **api:** clean-hexagonal settings retrofit (ADR-0020) ([#1613](https://github.com/MustardSeedNetworks/seed/issues/1613)) ([5d98097](https://github.com/MustardSeedNetworks/seed/commit/5d980976222a0ed2aad5ce459c7eb85cb4ec70b6))
* **api:** clean-hexagonal wifi retrofit (ADR-0020) ([#1615](https://github.com/MustardSeedNetworks/seed/issues/1615)) ([e903744](https://github.com/MustardSeedNetworks/seed/commit/e90374445d7b1eb66b2d1cb91cc40e9b6319973d))
* **api:** delete ServiceContainer, flatten services onto Server (D1) ([#1627](https://github.com/MustardSeedNetworks/seed/issues/1627)) ([feb198e](https://github.com/MustardSeedNetworks/seed/commit/feb198e3df9db18ebb83aa497535f550f8d18fc2))
* **api:** drop redundant in-handler method guards (registry is authoritative) ([#1597](https://github.com/MustardSeedNetworks/seed/issues/1597)) ([2abceb3](https://github.com/MustardSeedNetworks/seed/commit/2abceb33e30ec293007039cae1b14c4c159d9059))
* **api:** extract composed middleware chain into Server.Handler() ([#1404](https://github.com/MustardSeedNetworks/seed/issues/1404)) ([dd5e572](https://github.com/MustardSeedNetworks/seed/commit/dd5e572d6e04fb9dc9b7790dde5e4b3707556d00))
* **api:** extract drainJobSubstrate + test the shutdown drain ([#1628](https://github.com/MustardSeedNetworks/seed/issues/1628)) ([1b8d2cf](https://github.com/MustardSeedNetworks/seed/commit/1b8d2cf5c69833b0152a44b734b41b8aeb73c213))
* **api:** finish the profiles handler strangle (ADR-0020, WS-A11c) ([#1669](https://github.com/MustardSeedNetworks/seed/issues/1669)) ([c92f82b](https://github.com/MustardSeedNetworks/seed/commit/c92f82b865c1881b4dda210bef3ab07c0f81e657))
* **api:** flat transport mirrors for PathResponse + survey-import request ([#1464](https://github.com/MustardSeedNetworks/seed/issues/1464)) ([24a2b85](https://github.com/MustardSeedNetworks/seed/commit/24a2b85b6a3446e836f64c6d39aa4dc3562be6d1))
* **api:** retire the /security/pipeline/* endpoints (P7 retirement R1) ([#1507](https://github.com/MustardSeedNetworks/seed/issues/1507)) ([1ca258d](https://github.com/MustardSeedNetworks/seed/commit/1ca258dadb3dc232242018738e7901f877acebe9))
* **api:** route handler license reads through s.licenseManager() (D1 prep) ([#1626](https://github.com/MustardSeedNetworks/seed/issues/1626)) ([54318de](https://github.com/MustardSeedNetworks/seed/commit/54318de5ef736edddf58b1776f736ca05d14f787))
* **api:** route the config-read/write residuals through use-cases (ADR-0020, WS-A11a) ([#1665](https://github.com/MustardSeedNetworks/seed/issues/1665)) ([50d92e5](https://github.com/MustardSeedNetworks/seed/commit/50d92e5a89cc4ba7ef10db8691edbd3876bcf462))
* **api:** split GatewayResponse into a flat non-recursive transport DTO ([#1460](https://github.com/MustardSeedNetworks/seed/issues/1460)) ([9069be5](https://github.com/MustardSeedNetworks/seed/commit/9069be5ae6f1ba2cd74042d3eda44689c5d7f2e5))
* **api:** strangle alert inbox into a use-case (ADR-0020, WS-A8) ([#1662](https://github.com/MustardSeedNetworks/seed/issues/1662)) ([c25d4cf](https://github.com/MustardSeedNetworks/seed/commit/c25d4cf20fe0f1db1dfe8c8e443f42996e5a209d))
* **api:** strangle alert-rule handlers into alertsapp use-case (ADR-0016) ([#1557](https://github.com/MustardSeedNetworks/seed/issues/1557)) ([e08efba](https://github.com/MustardSeedNetworks/seed/commit/e08efba8530622279692898ddaba98e808c54743))
* **api:** strangle config backup/restore into a use-case (ADR-0020, WS-A9) ([#1663](https://github.com/MustardSeedNetworks/seed/issues/1663)) ([5460177](https://github.com/MustardSeedNetworks/seed/commit/54601779883293399a0472a98be3e78463b0f799))
* **api:** strangle device-discovery settings into a use-case (ADR-0020, WS-A1) ([#1655](https://github.com/MustardSeedNetworks/seed/issues/1655)) ([f39f91e](https://github.com/MustardSeedNetworks/seed/commit/f39f91e45d81fd13f26758f52d0a366edd1e3220))
* **api:** strangle diagnostic export into a use-case (ADR-0020, WS-A10) ([#1664](https://github.com/MustardSeedNetworks/seed/issues/1664)) ([b1774de](https://github.com/MustardSeedNetworks/seed/commit/b1774de2d1963efa22e21511783cc7d617808ac8))
* **api:** strangle engine-status into a use-case over the engine registry (ADR-0020) ([#1625](https://github.com/MustardSeedNetworks/seed/issues/1625)) ([1f2c242](https://github.com/MustardSeedNetworks/seed/commit/1f2c242a6af96780696974bf9dd2e212fff5265b))
* **api:** strangle health-checks settings into a use-case (ADR-0020, WS-A4) ([#1658](https://github.com/MustardSeedNetworks/seed/issues/1658)) ([6967217](https://github.com/MustardSeedNetworks/seed/commit/696721726d007f55b6a596b86e7f2ecfbc581a4e))
* **api:** strangle identity (users/oauth/tokens) into use-cases over repository ports (C4) ([#1624](https://github.com/MustardSeedNetworks/seed/issues/1624)) ([8c335f8](https://github.com/MustardSeedNetworks/seed/commit/8c335f82a8396e0ed5242f873a8a37abc6d0db58))
* **api:** strangle internal/api — ADR-0016 + Wi-Fi visibility phase 1 ([#1541](https://github.com/MustardSeedNetworks/seed/issues/1541)) ([a9c6fd0](https://github.com/MustardSeedNetworks/seed/commit/a9c6fd003acf303c50f505cb2195eee5fb781940))
* **api:** strangle ip-config + mtu handlers into networkapp (ADR-0016) ([#1555](https://github.com/MustardSeedNetworks/seed/issues/1555)) ([d9ae260](https://github.com/MustardSeedNetworks/seed/commit/d9ae2608964a93482d9410725f74c938a67c7273))
* **api:** strangle main settings into a use-case (ADR-0020, WS-A2) ([#1656](https://github.com/MustardSeedNetworks/seed/issues/1656)) ([c9f16ce](https://github.com/MustardSeedNetworks/seed/commit/c9f16cefacc7415254b49c5c3894e3a0b8ce950e))
* **api:** strangle polling-targets CRUD into a use-case (ADR-0020, WS-A7) ([#1661](https://github.com/MustardSeedNetworks/seed/issues/1661)) ([3640352](https://github.com/MustardSeedNetworks/seed/commit/364035220a43b59357a5716e12bf514aae3f9a6a))
* **api:** strangle profile handlers into profilesapp use-case (ADR-0016) ([#1554](https://github.com/MustardSeedNetworks/seed/issues/1554)) ([3236034](https://github.com/MustardSeedNetworks/seed/commit/323603425f0ac09841c33044498d0e55a7658300))
* **api:** strangle security settings into a use-case + fix SNMP deadlock (ADR-0020, WS-A3) ([#1657](https://github.com/MustardSeedNetworks/seed/issues/1657)) ([7146550](https://github.com/MustardSeedNetworks/seed/commit/714655090163ec6fe53fd43e9c97cc94ff479929))
* **api:** strangle settings handlers into settingsapp use-case (ADR-0016) ([#1550](https://github.com/MustardSeedNetworks/seed/issues/1550)) ([be4a415](https://github.com/MustardSeedNetworks/seed/commit/be4a415fdda3aa3e023997f4c48aec31365441ab))
* **api:** strangle the last residual handler config/db reaches (ADR-0020, WS-A) ([#1671](https://github.com/MustardSeedNetworks/seed/issues/1671)) ([ba8d183](https://github.com/MustardSeedNetworks/seed/commit/ba8d183ba3d0adcdae92314900526dc763c4d39e))
* **api:** strangle the log query into a use-case (ADR-0020, WS-A11b) ([#1668](https://github.com/MustardSeedNetworks/seed/issues/1668)) ([9e22a05](https://github.com/MustardSeedNetworks/seed/commit/9e22a0516eea99a31ed116b895b4824f9f3f7f18))
* **api:** strangle topology read endpoints into a use-case (ADR-0020, WS-A6) ([#1660](https://github.com/MustardSeedNetworks/seed/issues/1660)) ([b306028](https://github.com/MustardSeedNetworks/seed/commit/b30602829e09df79d561e39fedb0a3dffd7abade))
* **api:** strangle update handlers into internal/update/lifecycle (C3) ([#1620](https://github.com/MustardSeedNetworks/seed/issues/1620)) ([decba0c](https://github.com/MustardSeedNetworks/seed/commit/decba0c78f65dc2522fcfe6e5148cefe386304fa))
* **api:** strangle vulnerability-scanner settings into the security use-case (ADR-0020, WS-A5) ([#1659](https://github.com/MustardSeedNetworks/seed/issues/1659)) ([1d0d33e](https://github.com/MustardSeedNetworks/seed/commit/1d0d33edf428950482953cec542b4bb9b7c7299f))
* **api:** strangle wi-fi management + discovery handlers into wifiapp use-cases ([#1542](https://github.com/MustardSeedNetworks/seed/issues/1542)) ([469bb3a](https://github.com/MustardSeedNetworks/seed/commit/469bb3ab6f3e52d04af71895ec2b513ba687e674))
* **api:** use HasFeature("rest_api") for PAT minting gate ([#1281](https://github.com/MustardSeedNetworks/seed/issues/1281)) ([6135c25](https://github.com/MustardSeedNetworks/seed/commit/6135c25fb4962a3dda5bd0923274a3a0cb8214c1))
* **arch:** drop dead health_report.go, cutting harvest-&gt;health coupling (Phase 3 1b-ii) ([#1428](https://github.com/MustardSeedNetworks/seed/issues/1428)) ([6e311cd](https://github.com/MustardSeedNetworks/seed/commit/6e311cda7930a4470c0cf95ec2dc6914d1455c65))
* **arch:** relocate harvest to internal/modules/harvest (Phase 3 pilot 1a) ([#1427](https://github.com/MustardSeedNetworks/seed/issues/1427)) ([bd2e91e](https://github.com/MustardSeedNetworks/seed/commit/bd2e91eb2166efc6b8cfb38f0fb6dec3918e6579))
* camelcase the sso-config + cve-db apis; finish OUR de-grandfathering ([#1608](https://github.com/MustardSeedNetworks/seed/issues/1608)) ([e072884](https://github.com/MustardSeedNetworks/seed/commit/e0728848990f356d9a4c085113cf6df677adb746))
* **capture:** add Capture port + pcap/nullcapture adapters (Phase 6 S1a) ([#1487](https://github.com/MustardSeedNetworks/seed/issues/1487)) ([bf6506f](https://github.com/MustardSeedNetworks/seed/commit/bf6506f74a67c97e087a871e60a509d1f078b573))
* **capture:** route discovery/dhcp/vlan capture through the port (Phase 6 S1b) ([#1488](https://github.com/MustardSeedNetworks/seed/issues/1488)) ([f101c00](https://github.com/MustardSeedNetworks/seed/commit/f101c0037aca2e1e262e363d22042407e9dfe66b))
* **ci:** add domain-purity depguard rules for six capability packages (WS-C4) ([#1697](https://github.com/MustardSeedNetworks/seed/issues/1697)) ([134e9eb](https://github.com/MustardSeedNetworks/seed/commit/134e9ebd57c7fb54c09081c2fd0bed7a774deb4d))
* **ci:** empty the json-casing baseline; exempt external adapters by marker (ADR-0010 revised) ([#1684](https://github.com/MustardSeedNetworks/seed/issues/1684)) ([1df12dd](https://github.com/MustardSeedNetworks/seed/commit/1df12dd6c5a80fd8a9ade6b746aea8aabbe0be66))
* **config:** drop the unused pipeline config (P7 retirement follow-up) ([#1509](https://github.com/MustardSeedNetworks/seed/issues/1509)) ([506f455](https://github.com/MustardSeedNetworks/seed/commit/506f455727aaaa79ddad8e883e5cfcab7c2c86db))
* **config:** reject plaintext credentials, delete legacy v0/JWT path ([#1623](https://github.com/MustardSeedNetworks/seed/issues/1623)) ([05350bf](https://github.com/MustardSeedNetworks/seed/commit/05350bfbece01b143d7f7fde135fa52249d6bc6e))
* **contract:** retire hand-maintained TS twins for 6 generated DTOs ([#1424](https://github.com/MustardSeedNetworks/seed/issues/1424)) ([7929ef4](https://github.com/MustardSeedNetworks/seed/commit/7929ef40f888e6cd95dd00346ad11b485b4c4516))
* **database:** add boolean CHECK + credentials_id FK hardening (ADR-0006, Phase 5b-4) ([#1480](https://github.com/MustardSeedNetworks/seed/issues/1480)) ([bf71ff8](https://github.com/MustardSeedNetworks/seed/commit/bf71ff8926a831a3d44c60d985b2ef96abdca5e3))
* **database:** convert goose baseline to STRICT tables (ADR-0006, Phase 5b-3) ([#1479](https://github.com/MustardSeedNetworks/seed/issues/1479)) ([d12a5fc](https://github.com/MustardSeedNetworks/seed/commit/d12a5fc3c11261f1dc267ebf67200c48df9bf3d1))
* **database:** decompose the discovery repository god-file by entity (WS-D) ([#1702](https://github.com/MustardSeedNetworks/seed/issues/1702)) ([57e1fbe](https://github.com/MustardSeedNetworks/seed/commit/57e1fbe40c031584e0d32cac9eb6c381416aa473))
* decompose four WS-D god-files by role (arp, users, snmp, engine) ([#1709](https://github.com/MustardSeedNetworks/seed/issues/1709)) ([cb8e937](https://github.com/MustardSeedNetworks/seed/commit/cb8e9375184d9e8881a1bb8465abcd020d19b12f))
* decompose seven more WS-D god-files by role (database, alerts, registry, netif, iperf installer) ([#1710](https://github.com/MustardSeedNetworks/seed/issues/1710)) ([ec72335](https://github.com/MustardSeedNetworks/seed/commit/ec723354cd0271bb704730784cce1556aa1c7ba3))
* **dhcp:** split lease-file parsing out of the dhcp god-file (WS-D) ([#1700](https://github.com/MustardSeedNetworks/seed/issues/1700)) ([d4c7680](https://github.com/MustardSeedNetworks/seed/commit/d4c76808c3e747ea8e94cc1a0726211d1acbe15e))
* **discovery:** camelcase the problem-detection api (no grandfathering) ([#1605](https://github.com/MustardSeedNetworks/seed/issues/1605)) ([5aff651](https://github.com/MustardSeedNetworks/seed/commit/5aff651975a10b85fec246dbf2a7820a0966ba16))
* **discovery:** decompose the fingerprint god-file by role (WS-D) ([#1708](https://github.com/MustardSeedNetworks/seed/issues/1708)) ([b90b0e2](https://github.com/MustardSeedNetworks/seed/commit/b90b0e26bed21434497c3edaea1a6bb77edef93e))
* **discovery:** decompose the traceroute god-file by protocol (WS-D) ([#1705](https://github.com/MustardSeedNetworks/seed/issues/1705)) ([05fccd7](https://github.com/MustardSeedNetworks/seed/commit/05fccd76ef4b15dcef67b17fe1bb4d481f0b5b9f))
* **discovery:** delete the pipeline orchestrator (P7 retirement R2) ([#1508](https://github.com/MustardSeedNetworks/seed/issues/1508)) ([4a15394](https://github.com/MustardSeedNetworks/seed/commit/4a1539463eb1ce0abc1795c9281a2ac0f062eeee))
* **discovery:** drive Engine collectors through ports (adr-0018) ([#1592](https://github.com/MustardSeedNetworks/seed/issues/1592)) ([9edde7b](https://github.com/MustardSeedNetworks/seed/commit/9edde7b6031041b66b59506e56cfe25870684934))
* **discovery:** express scan as stage ports (adr-0018, phase 6) ([#1564](https://github.com/MustardSeedNetworks/seed/issues/1564)) ([0757fde](https://github.com/MustardSeedNetworks/seed/commit/0757fdeeec4bcc78a0d63d94e65c18c8321ff1b5))
* **discovery:** extract name/identity resolution to resolve leaf (adr-0018) ([#1589](https://github.com/MustardSeedNetworks/seed/issues/1589)) ([a874afd](https://github.com/MustardSeedNetworks/seed/commit/a874afd779d066ecf507d0130db5d2f8da3e3eba))
* **discovery:** relocate bluetooth collector to enumerate stage (adr-0018) ([#1595](https://github.com/MustardSeedNetworks/seed/issues/1595)) ([4933b79](https://github.com/MustardSeedNetworks/seed/commit/4933b79351872eba417584471a1e8c6d73b37ddb))
* **discovery:** relocate internal/services/discovery -&gt; internal/discovery (Phase 6 S3) ([#1489](https://github.com/MustardSeedNetworks/seed/issues/1489)) ([bbe72a6](https://github.com/MustardSeedNetworks/seed/commit/bbe72a62dbb9c2992ee56ae03b1fd9a8f063dd2e))
* **discovery:** relocate port-scan leaf to fingerprint stage (adr-0018) ([#1587](https://github.com/MustardSeedNetworks/seed/issues/1587)) ([e598809](https://github.com/MustardSeedNetworks/seed/commit/e5988094e2e6458f276cda5bcb172a8a63ccacc7))
* **discovery:** relocate the vuln assessment stage into a subpackage (adr-0018) ([#1570](https://github.com/MustardSeedNetworks/seed/issues/1570)) ([cefe714](https://github.com/MustardSeedNetworks/seed/commit/cefe714738a892acc98d2319418dd2f1670583e9))
* **discovery:** relocate wi-fi collector to enumerate + camelcase the wi-fi api (adr-0018) ([#1596](https://github.com/MustardSeedNetworks/seed/issues/1596)) ([6d2f3d8](https://github.com/MustardSeedNetworks/seed/commit/6d2f3d8a83198da719bdd4d4f6b6339cb8ea3398))
* **discovery:** relocate wired+service collector to enumerate stage (adr-0018) ([#1600](https://github.com/MustardSeedNetworks/seed/issues/1600)) ([9139cbe](https://github.com/MustardSeedNetworks/seed/commit/9139cbe31b746e1cc01d445263cec29284bf8737))
* drop dead Module vestige (api.Modules→BackgroundComponents, reporting.Module→Service) ([#1450](https://github.com/MustardSeedNetworks/seed/issues/1450)) ([a8d0e6d](https://github.com/MustardSeedNetworks/seed/commit/a8d0e6d1c13b443bba616d2a97e54dfd86a91ccd))
* **e2e:** rename mockAuthenticated -&gt; skipSetupWizard ([#1149](https://github.com/MustardSeedNetworks/seed/issues/1149)) ([4189799](https://github.com/MustardSeedNetworks/seed/commit/4189799c06b085ea625a8b551b4ff6b7f12e1ede))
* **harvest:** extract ReportRepo port into adapters/store ring ([#1431](https://github.com/MustardSeedNetworks/seed/issues/1431)) ([62302ee](https://github.com/MustardSeedNetworks/seed/commit/62302ee474538f519a66e57b26e228e2310f2437))
* **harvest:** extract Schedule/Metrics/Export repos; module is persistence-free ([#1432](https://github.com/MustardSeedNetworks/seed/issues/1432)) ([aab9220](https://github.com/MustardSeedNetworks/seed/commit/aab9220a01b5901685fbdab9b4c26b10c144daef))
* **health:** delete the dead health_check_results read-path (ADR-0026) ([#1636](https://github.com/MustardSeedNetworks/seed/issues/1636)) ([ded0f2b](https://github.com/MustardSeedNetworks/seed/commit/ded0f2bd43ee077374a9bb5322a4f4413782bf37))
* **health:** make health surface persistence-free (WS-B) ([#1678](https://github.com/MustardSeedNetworks/seed/issues/1678)) ([3215b97](https://github.com/MustardSeedNetworks/seed/commit/3215b97f13640d680083445865add9d5b27fcd16))
* **iperf:** decompose the iperf god-file by role (WS-D) ([#1706](https://github.com/MustardSeedNetworks/seed/issues/1706)) ([62db623](https://github.com/MustardSeedNetworks/seed/commit/62db62346e008343e74d02b7849c1c82013b1aa8))
* **paths:** drop legacy config-name fallback and dead DetectLegacyConfig ([#1609](https://github.com/MustardSeedNetworks/seed/issues/1609)) ([7b0c6f9](https://github.com/MustardSeedNetworks/seed/commit/7b0c6f926416c2dd9ee054497d6ee64785b0c609))
* **polling:** relocate PollingTarget to domain pkg + orchestrator ports, make persistence-free (WS-B) ([#1675](https://github.com/MustardSeedNetworks/seed/issues/1675)) ([74c4162](https://github.com/MustardSeedNetworks/seed/commit/74c4162e637d459ad2be551b13e49e0489796b2c))
* **probe:** narrow persistence port to domain types (WS-B1) ([#1672](https://github.com/MustardSeedNetworks/seed/issues/1672)) ([e07d928](https://github.com/MustardSeedNetworks/seed/commit/e07d9285c75763bdd12bc59b3c59f10a06b6a4bb))
* **r4a:** consolidate wifi under internal/wifi (was internal/canopy) ([#1444](https://github.com/MustardSeedNetworks/seed/issues/1444)) ([fd1fe13](https://github.com/MustardSeedNetworks/seed/commit/fd1fe13b721d0d58ae797a1fe73a3522ef48a740))
* **r4a:** descriptive api service groupings (Sap/Canopy/Roots -&gt; Diagnostics/Wireless) ([52a8371](https://github.com/MustardSeedNetworks/seed/commit/52a8371826c37580fa79ef21cb3aae9becb4828f))
* **r4a:** group network diagnostics under internal/diagnostics ([#1445](https://github.com/MustardSeedNetworks/seed/issues/1445)) ([7cc3b15](https://github.com/MustardSeedNetworks/seed/commit/7cc3b15a9c0656d730c8fed544b43d283807acde))
* **r4a:** move guestaudit to internal/security (was services/shell) ([#1446](https://github.com/MustardSeedNetworks/seed/issues/1446)) ([94edf22](https://github.com/MustardSeedNetworks/seed/commit/94edf2241de30451c06fa47f90857ef8ad3f0f21))
* **r4a:** rename harvest module to reporting (internal) ([#1448](https://github.com/MustardSeedNetworks/seed/issues/1448)) ([3ad9d58](https://github.com/MustardSeedNetworks/seed/commit/3ad9d581ce7777a09d9247bde715ae70abf3023b))
* **reconcile:** delete the dead canopy module facade (R1) ([#1442](https://github.com/MustardSeedNetworks/seed/issues/1442)) ([55f8a27](https://github.com/MustardSeedNetworks/seed/commit/55f8a275e458112132811374a0f17756d252c481))
* **reconcile:** delete the dead sap module facade (R2) ([#1443](https://github.com/MustardSeedNetworks/seed/issues/1443)) ([b1895d4](https://github.com/MustardSeedNetworks/seed/commit/b1895d427ed1e467ac3638d3dee2c4e57496c55b))
* **reconcile:** delete the dead shell module facade (R1) ([#1441](https://github.com/MustardSeedNetworks/seed/issues/1441)) ([b75c884](https://github.com/MustardSeedNetworks/seed/commit/b75c8847fded262f01755850b95e827034a34445))
* rename botanical API routes + internal identifiers to meaningful names ([#1451](https://github.com/MustardSeedNetworks/seed/issues/1451)) ([bf1b061](https://github.com/MustardSeedNetworks/seed/commit/bf1b06120402e6db60df99ae1feda6296fdcfc56))
* **retention:** relocate rollup SQL adapters to internal/database (WS-B5) ([#1677](https://github.com/MustardSeedNetworks/seed/issues/1677)) ([7370c51](https://github.com/MustardSeedNetworks/seed/commit/7370c515dfd01046fd9c666a4a9a2c73c1edca34))
* **roots:** delete the production-dead roots module skeleton ([#1439](https://github.com/MustardSeedNetworks/seed/issues/1439)) ([47a8952](https://github.com/MustardSeedNetworks/seed/commit/47a8952ba6e83f66b1316158b9c033cd23132905))
* **roots:** drop dead subpackages and unused db; module persistence-free ([#1438](https://github.com/MustardSeedNetworks/seed/issues/1438)) ([f3195b0](https://github.com/MustardSeedNetworks/seed/commit/f3195b0993d0c6e4b3706c2397b15f2ffcf7dee7))
* **roots:** relocate internal/pipeline to internal/modules/roots ([#1435](https://github.com/MustardSeedNetworks/seed/issues/1435)) ([307d447](https://github.com/MustardSeedNetworks/seed/commit/307d447ca31e6a14995fedaa2a3007807ca204a2))
* **settings:** decompose the management god-file by role (WS-D) ([#1699](https://github.com/MustardSeedNetworks/seed/issues/1699)) ([54b3399](https://github.com/MustardSeedNetworks/seed/commit/54b33993b3a6553c525855a26abce9fe2474cd78))
* **snmp:** decompose the interface god-file by query area (WS-D) ([#1701](https://github.com/MustardSeedNetworks/seed/issues/1701)) ([cdbbc18](https://github.com/MustardSeedNetworks/seed/commit/cdbbc1828be47086d87f569761a7397402ec273d))
* **survey:** decompose the report god-file by role (WS-D) ([#1703](https://github.com/MustardSeedNetworks/seed/issues/1703)) ([b19db25](https://github.com/MustardSeedNetworks/seed/commit/b19db25c085437971690df31a103daa5f1869926))
* **survey:** decompose the survey manager god-file by role (WS-D) ([#1704](https://github.com/MustardSeedNetworks/seed/issues/1704)) ([c06374a](https://github.com/MustardSeedNetworks/seed/commit/c06374a2641f881582e3245220dba2df66b9aaf6))
* **topology:** relocate row types to domain pkgs, make persistence-free (WS-B) ([#1673](https://github.com/MustardSeedNetworks/seed/issues/1673)) ([e768fcc](https://github.com/MustardSeedNetworks/seed/commit/e768fcc7b884fd387b87faf46a799ca4740f7256))
* **ui:** a11y brand-fill text, tokenize inset shadow, guard rgb/hsl ([#1258](https://github.com/MustardSeedNetworks/seed/issues/1258)) ([e63d1ff](https://github.com/MustardSeedNetworks/seed/commit/e63d1ff9e9a44bd3937d1ddecd7dfba6b9de8345))
* **ui:** decompose app.tsx god component into AppShell + useAppOrchestration (b1) ([#1578](https://github.com/MustardSeedNetworks/seed/issues/1578)) ([c58408d](https://github.com/MustardSeedNetworks/seed/commit/c58408d817a8cd8d2496b57e4159dc6b3a9fd58c))
* **ui:** function-first sidebar nav IA, retire botanical metaphor (M1, [#1452](https://github.com/MustardSeedNetworks/seed/issues/1452)) ([#1681](https://github.com/MustardSeedNetworks/seed/issues/1681)) ([546d937](https://github.com/MustardSeedNetworks/seed/commit/546d93724dd5f26a7ba984b32a0923bc61fe1ff2))
* **ui:** isolate T568B wire palette; tokenize stray headings + z-index ([#1250](https://github.com/MustardSeedNetworks/seed/issues/1250)) ([624ed74](https://github.com/MustardSeedNetworks/seed/commit/624ed74473879e7f89a88320acad3ed8b780d19e))
* **ui:** migrate component palette leaks to semantic/log/cat tokens ([#1248](https://github.com/MustardSeedNetworks/seed/issues/1248)) ([9599127](https://github.com/MustardSeedNetworks/seed/commit/9599127a9fae97777540817ee6fde32678889aef))
* **ui:** remove dead class-helpers; move design-system colors onto tokens ([#1247](https://github.com/MustardSeedNetworks/seed/issues/1247)) ([25a9b11](https://github.com/MustardSeedNetworks/seed/commit/25a9b11a4e4d8ab1aafe099b75703e008e1c169d))
* **ui:** remove the dead pipeline UI now that discovery rides jobs (P7 S3.3) ([#1506](https://github.com/MustardSeedNetworks/seed/issues/1506)) ([21e90e7](https://github.com/MustardSeedNetworks/seed/commit/21e90e79b3a5e0e56c2f52a8338c9620143068f1))
* **ui:** replace HeaderBar inline SVGs with lucide icons (m2) ([#1582](https://github.com/MustardSeedNetworks/seed/issues/1582)) ([3932184](https://github.com/MustardSeedNetworks/seed/commit/39321848d97bb60858b001c31b05e7a4e19e2f67))
* **ui:** replace window event test-orchestration bus with a zustand store ([#1574](https://github.com/MustardSeedNetworks/seed/issues/1574)) ([ea5b59e](https://github.com/MustardSeedNetworks/seed/commit/ea5b59e7a6682434691c50dde92773f784c80ff7))
* **ui:** single canonical SeedLogo brand mark (m3) ([#1580](https://github.com/MustardSeedNetworks/seed/issues/1580)) ([90663a6](https://github.com/MustardSeedNetworks/seed/commit/90663a68e3e35ef516aa645ca25ad61d963cfb46))
* **ui:** slim HeaderBar — kill sidebar duplicates, logout to profile menu (Phase 2) ([#1227](https://github.com/MustardSeedNetworks/seed/issues/1227)) ([8dfd648](https://github.com/MustardSeedNetworks/seed/commit/8dfd64865592d9fa3d38b018ac6d78b1136759da))
* **ui:** tokenize all design primitives (Phase 0 harmonization) ([#1221](https://github.com/MustardSeedNetworks/seed/issues/1221)) ([24fb448](https://github.com/MustardSeedNetworks/seed/commit/24fb4488a9111da49400bffd41f849c70115e9cd))
* **ui:** write heatmap legend gradient in hex, not rgb ([#1260](https://github.com/MustardSeedNetworks/seed/issues/1260)) ([f873261](https://github.com/MustardSeedNetworks/seed/commit/f87326152abc5e3effb8ff0faa18c7e078726494))
* **vuln:** decompose the scanner god-file by role (WS-D) ([#1707](https://github.com/MustardSeedNetworks/seed/issues/1707)) ([2701fef](https://github.com/MustardSeedNetworks/seed/commit/2701fefb81f63ea051e664f0688dda0dc5ecc2f9))


### Documentation

* **adr-0010:** revise to pure boundary mapping — wire is 100% camelCase, no exceptions ([#1683](https://github.com/MustardSeedNetworks/seed/issues/1683)) ([0259e3d](https://github.com/MustardSeedNetworks/seed/commit/0259e3d39c94e60887446307f33487e02fc6cde1))
* **adr:** add discovery pipeline stage split design (adr-0018, phase 6) ([#1563](https://github.com/MustardSeedNetworks/seed/issues/1563)) ([9a7de5a](https://github.com/MustardSeedNetworks/seed/commit/9a7de5ab0878b2f0077ee65ed78d8afd141ac92f))
* **adr:** ADR-0021 persist anomaly engine in SQL + converge all sources ([#1619](https://github.com/MustardSeedNetworks/seed/issues/1619)) ([d2d367a](https://github.com/MustardSeedNetworks/seed/commit/d2d367a67f0e95302d593ad65e0da8b4c3f7628f))
* **adr:** bluetooth live-scan capture port (ADR-0013) ([#1522](https://github.com/MustardSeedNetworks/seed/issues/1522)) ([1554100](https://github.com/MustardSeedNetworks/seed/commit/15541009de31d15ab7f5e6ec1babddf73d374b41))
* **adr:** broaden ADR-0010 into the full naming standard (file/dir audit) ([#1515](https://github.com/MustardSeedNetworks/seed/issues/1515)) ([899ac20](https://github.com/MustardSeedNetworks/seed/commit/899ac2060f226c280171de1fb61890713ecba259))
* **adr:** config validation schema is a constraints validator (ADR-0014) ([#1525](https://github.com/MustardSeedNetworks/seed/issues/1525)) ([0f6c99b](https://github.com/MustardSeedNetworks/seed/commit/0f6c99b43a9fc27849c6fd1e364cae1cfb2142a1))
* **adr:** design daily rollups for the anomaly store (ADR-0028) ([#1649](https://github.com/MustardSeedNetworks/seed/issues/1649)) ([1150b81](https://github.com/MustardSeedNetworks/seed/commit/1150b8144ff471aa7534648dbf8172c3ba5baea6))
* **adr:** establish identifier casing conventions (P8.0) ([#1513](https://github.com/MustardSeedNetworks/seed/issues/1513)) ([dc96fdb](https://github.com/MustardSeedNetworks/seed/commit/dc96fdbc942abb48c11798ffd54890da82848a74))
* **adr:** hygiene pass — honest statuses + two as-built ADRs ([#1622](https://github.com/MustardSeedNetworks/seed/issues/1622)) ([db669f7](https://github.com/MustardSeedNetworks/seed/commit/db669f7615fe7082a8d2b9de875475178d8ee492))
* **adr:** network anomaly engine + Wi-Fi monitor capture/decode ([#1521](https://github.com/MustardSeedNetworks/seed/issues/1521)) ([995c65e](https://github.com/MustardSeedNetworks/seed/commit/995c65edf79bde4bf39cabaa852bcd2d74616a3e))
* **adr:** probe is the active-monitoring anomaly source (ADR-0025) ([#1634](https://github.com/MustardSeedNetworks/seed/issues/1634)) ([58370b8](https://github.com/MustardSeedNetworks/seed/commit/58370b8128df232344cd26beb435f06645160c9e))
* **adr:** record discovery orchestrator convergence, defer fold+schema to P7 (Phase 6 S4) ([#1490](https://github.com/MustardSeedNetworks/seed/issues/1490)) ([f7aaba8](https://github.com/MustardSeedNetworks/seed/commit/f7aaba83d3a81d57c4a73a986244bdf564112e35))
* **adr:** record outbox deferral with a trigger; mark jobs durability done (ADR-0004/0005) ([#1486](https://github.com/MustardSeedNetworks/seed/issues/1486)) ([55fb3ef](https://github.com/MustardSeedNetworks/seed/commit/55fb3ef8bc7a6347d2f15c7c63b1249c52c62e34))
* **adr:** record that profile/settings UI types are a curated view (P7 S6 close) ([#1511](https://github.com/MustardSeedNetworks/seed/issues/1511)) ([a9f6a04](https://github.com/MustardSeedNetworks/seed/commit/a9f6a040273de0d34a7d6c1a5268f497643957d3))
* **adr:** record the fingerprint-stage relocation design (adr-0018, phase 6) ([#1571](https://github.com/MustardSeedNetworks/seed/issues/1571)) ([53b5884](https://github.com/MustardSeedNetworks/seed/commit/53b58841d43b3bed3c80e919e77b4154dda16052))
* **adr:** scope migrating health-checks onto probe, then renaming (ADR-0027) ([#1640](https://github.com/MustardSeedNetworks/seed/issues/1640)) ([a7da0da](https://github.com/MustardSeedNetworks/seed/commit/a7da0da7a4522dd7b37e2f18c41a754b3c57026b))
* **adr:** separate credential data-encryption key from auth jwt secret (ADR-0015) ([#1527](https://github.com/MustardSeedNetworks/seed/issues/1527)) ([3bdde72](https://github.com/MustardSeedNetworks/seed/commit/3bdde726e3109f467b866b883baf165d7c293831))
* align makefile local build scope ([bdb4875](https://github.com/MustardSeedNetworks/seed/commit/bdb4875218731c32c26a8cea0388a51291966cc7))
* **arch:** correct Phase 5 persistence status (5b schema work is done) ([#1558](https://github.com/MustardSeedNetworks/seed/issues/1558)) ([723d470](https://github.com/MustardSeedNetworks/seed/commit/723d470b6c9914a2f4739129e44ca93ccb4cc1ad))
* **architecture:** add generated route inventory (183 routes) ([#1403](https://github.com/MustardSeedNetworks/seed/issues/1403)) ([2718a78](https://github.com/MustardSeedNetworks/seed/commit/2718a781539964298d754e830492fcd5cf962e57))
* **architecture:** add Phase 3 hexagon extraction plan (harvest pilot) ([#1426](https://github.com/MustardSeedNetworks/seed/issues/1426)) ([966e20d](https://github.com/MustardSeedNetworks/seed/commit/966e20d10d92c2f384e5a06c43d89200d423b770))
* **architecture:** add re-architecture blueprint and ADRs 0001-0006 ([#1401](https://github.com/MustardSeedNetworks/seed/issues/1401)) ([3268b1f](https://github.com/MustardSeedNetworks/seed/commit/3268b1f6d512d42d4d64d8efdb5eca734fda7b21))
* **architecture:** add the architecture completion plan (no-shortcuts strangle finish) ([#1654](https://github.com/MustardSeedNetworks/seed/issues/1654)) ([4b189f1](https://github.com/MustardSeedNetworks/seed/commit/4b189f12644392cad33446086d1854d55eed326a))
* **architecture:** reconcile ADR-0005 + blueprint §8 to implemented jobs state ([#1475](https://github.com/MustardSeedNetworks/seed/issues/1475)) ([5ff8d9d](https://github.com/MustardSeedNetworks/seed/commit/5ff8d9d144b13fae0add3bf5e65a2237aa092ace))
* **architecture:** record Phase 3 harvest status + ReportRepo execution recipe ([#1430](https://github.com/MustardSeedNetworks/seed/issues/1430)) ([56775bb](https://github.com/MustardSeedNetworks/seed/commit/56775bb2b74efe2d592c183caf3ffbca890e5863))
* **arch:** mark harvest→reporting done in reconcile §0 ([#1448](https://github.com/MustardSeedNetworks/seed/issues/1448)) ([#1449](https://github.com/MustardSeedNetworks/seed/issues/1449)) ([7c30658](https://github.com/MustardSeedNetworks/seed/commit/7c30658829bbb0a3b4de60464a0c9d6249185205))
* **arch:** phase 3 reconcile proposal — one composition root + descriptive names ([#1440](https://github.com/MustardSeedNetworks/seed/issues/1440)) ([738288c](https://github.com/MustardSeedNetworks/seed/commit/738288ce1dc82e673408c3b4622f767131c1efa3))
* **arch:** record R4b code-vs-brand split ([#1450](https://github.com/MustardSeedNetworks/seed/issues/1450), [#1451](https://github.com/MustardSeedNetworks/seed/issues/1451)) + defer Phase 3.x IA redesign ([#1452](https://github.com/MustardSeedNetworks/seed/issues/1452)) ([5aecbc9](https://github.com/MustardSeedNetworks/seed/commit/5aecbc9da489e13ed7766db6ddbaa158c47acc46))
* **arch:** record reconcile execution status (checkpoint) ([#1447](https://github.com/MustardSeedNetworks/seed/issues/1447)) ([e26385d](https://github.com/MustardSeedNetworks/seed/commit/e26385d26959e20b587a17aba63d57d044f7dd2a))
* **phase3:** mark harvest pilot complete — §7 docs gate closed ([#1434](https://github.com/MustardSeedNetworks/seed/issues/1434)) ([458ae8b](https://github.com/MustardSeedNetworks/seed/commit/458ae8b37af7bd5c5eaa4dba53b767e7cc4b85e8))
* reconcile stale botanical routes + ring paths after the rename ([#1453](https://github.com/MustardSeedNetworks/seed/issues/1453)) ([16d22d3](https://github.com/MustardSeedNetworks/seed/commit/16d22d3e97c781cc33bc2a75a60910ec1669c7bb))
* **ui:** add STATE.md state-placement guide (l2) ([#1583](https://github.com/MustardSeedNetworks/seed/issues/1583)) ([02f995c](https://github.com/MustardSeedNetworks/seed/commit/02f995c5b0ad82ea767ffce85abc684099ad863d))
* **ws-b:** close B3 — identity is the documented ADR-0024 exception ([#1679](https://github.com/MustardSeedNetworks/seed/issues/1679)) ([2bd9ab6](https://github.com/MustardSeedNetworks/seed/commit/2bd9ab6ccde0436c13ec38c172e5f3525723cb9f))


### Tests

* **api:** add golden HTTP characterization harness (public routes) ([#1402](https://github.com/MustardSeedNetworks/seed/issues/1402)) ([a9a50c2](https://github.com/MustardSeedNetworks/seed/commit/a9a50c2a61dd0cc8d56ab116e17037ef9f240bb8))
* **api:** full-chain auth-boundary golden harness (Phase 0) ([#1405](https://github.com/MustardSeedNetworks/seed/issues/1405)) ([ec8d40c](https://github.com/MustardSeedNetworks/seed/commit/ec8d40cf2a56df11d2b337bc0993ad647be3f42b))
* **auth:** lock the first-run no-usable-default-password invariant ([#1242](https://github.com/MustardSeedNetworks/seed/issues/1242)) ([#1585](https://github.com/MustardSeedNetworks/seed/issues/1585)) ([322c902](https://github.com/MustardSeedNetworks/seed/commit/322c902a9ea9877b7865ca2cfdac926665d6ec2b))
* **auth:** pin the CSRF exempt-list with a coverage gate ([#1223](https://github.com/MustardSeedNetworks/seed/issues/1223)) ([#1584](https://github.com/MustardSeedNetworks/seed/issues/1584)) ([ddb05de](https://github.com/MustardSeedNetworks/seed/commit/ddb05dece69e7e5c63a0fc7ef6ea6282412eb19c))
* **config:** cover the profile save-&gt;apply round-trip (close ADR-0009 [#1](https://github.com/MustardSeedNetworks/seed/issues/1)) ([#1512](https://github.com/MustardSeedNetworks/seed/issues/1512)) ([39664c2](https://github.com/MustardSeedNetworks/seed/commit/39664c270df34236e669b4d3af7ecda8d4b7bedd))
* **contract:** enforce the non-recursive transport policy in CI ([#1423](https://github.com/MustardSeedNetworks/seed/issues/1423)) ([8a74a5e](https://github.com/MustardSeedNetworks/seed/commit/8a74a5ed2542c51616c0dc5b5f34afd4855d055b))
* **contract:** round-trip guardrail — covered DTOs validate against their schema ([#1417](https://github.com/MustardSeedNetworks/seed/issues/1417)) ([869de92](https://github.com/MustardSeedNetworks/seed/commit/869de920fa71458eae1560abdaf724e34d9fa4c5))
* **database:** add schema-snapshot regression gate (ADR-0006, Phase 5a) ([#1476](https://github.com/MustardSeedNetworks/seed/issues/1476)) ([48cff18](https://github.com/MustardSeedNetworks/seed/commit/48cff18f086be1985040fed998900eea800bba70))
* **e2e:** 4 coverage-gaps testids - profile/logs/discovery modals ([#1311](https://github.com/MustardSeedNetworks/seed/issues/1311)) ([0887695](https://github.com/MustardSeedNetworks/seed/commit/0887695b139b189bffdafcf6ce5cc87edcd5d872))
* **e2e:** appearance-settings-section testid, migrate 3 sites ([#1303](https://github.com/MustardSeedNetworks/seed/issues/1303)) ([3076866](https://github.com/MustardSeedNetworks/seed/commit/307686653526ef683ea936902705bac38786262a))
* **e2e:** collapse 3 OR-fallback empty-state regexes + drop auto-save junk ([#1313](https://github.com/MustardSeedNetworks/seed/issues/1313)) ([d00da8a](https://github.com/MustardSeedNetworks/seed/commit/d00da8accc50260e71eb441606c3b8ccef1a6a59))
* **e2e:** delete 21 advisory-tier-perma-failing tests across 9 files ([#1318](https://github.com/MustardSeedNetworks/seed/issues/1318)) ([b04ba10](https://github.com/MustardSeedNetworks/seed/commit/b04ba10813dfaf963235d8a21dc2ae020627fd10))
* **e2e:** delete 3 remaining failing tests - threshold precondition + 2 logout ([#1319](https://github.com/MustardSeedNetworks/seed/issues/1319)) ([370b056](https://github.com/MustardSeedNetworks/seed/commit/370b0561d54fca99382070fca864751de09187cf))
* **e2e:** delete 5 gated error-scenarios tests, migrate retry to login-submit ([#1312](https://github.com/MustardSeedNetworks/seed/issues/1312)) ([a035841](https://github.com/MustardSeedNetworks/seed/commit/a03584161dce36b78feacc12247f74b73aa0029d))
* **e2e:** delete 8 junk tests from error-scenarios.spec.ts ([#1294](https://github.com/MustardSeedNetworks/seed/issues/1294)) ([8784fe3](https://github.com/MustardSeedNetworks/seed/commit/8784fe33051d8a02b3e96353465614a18d3c1bb4))
* **e2e:** delete coverage-gaps.spec.ts - tests non-existent UI ([#1314](https://github.com/MustardSeedNetworks/seed/issues/1314)) ([99e8a0b](https://github.com/MustardSeedNetworks/seed/commit/99e8a0bb434aa642b44ac41cc1613f4aa14ea89e))
* **e2e:** delete responsive.spec.ts wholesale ([#1296](https://github.com/MustardSeedNetworks/seed/issues/1296)) ([7ee0de8](https://github.com/MustardSeedNetworks/seed/commit/7ee0de8645c70519e903f574790156b270d8bae9))
* **e2e:** delete setup-wizard.spec.ts wholesale ([#1305](https://github.com/MustardSeedNetworks/seed/issues/1305)) ([7513300](https://github.com/MustardSeedNetworks/seed/commit/7513300823bd3edaf767665fe1e2a78c29873cb2))
* **e2e:** drop tautological scroll test + finish responsive [class*=card] migration ([#1292](https://github.com/MustardSeedNetworks/seed/issues/1292)) ([cf047ca](https://github.com/MustardSeedNetworks/seed/commit/cf047cae204ca0e368df1a1a6a1bd829080822fd))
* **e2e:** explicit toBeVisible wait between profile and logout click ([#1288](https://github.com/MustardSeedNetworks/seed/issues/1288)) ([bd8eec6](https://github.com/MustardSeedNetworks/seed/commit/bd8eec6f8148eb6ca1f45c89270989b482f8ba19))
* **e2e:** fix error-scenarios stale mock prefixes + tighten cross-browser assertion ([#1289](https://github.com/MustardSeedNetworks/seed/issues/1289)) ([3d62c8f](https://github.com/MustardSeedNetworks/seed/commit/3d62c8f1bf2265bd6f492ed7e29bea65e1184b99))
* **e2e:** fix rotating post-login dashboard flake in auth-complete ([#1588](https://github.com/MustardSeedNetworks/seed/issues/1588)) ([d7689b9](https://github.com/MustardSeedNetworks/seed/commit/d7689b93b0d0b65eb28e8ea5742578c88571449a))
* **e2e:** gateway-* + page-header-help-* testids, rewrite gateway.spec.ts ([#1304](https://github.com/MustardSeedNetworks/seed/issues/1304)) ([e3e4f97](https://github.com/MustardSeedNetworks/seed/commit/e3e4f97302c0106dd0772632993e99bc2f2e7093))
* **e2e:** login-submit testid, migrate 24 sign-in regex sites ([#1306](https://github.com/MustardSeedNetworks/seed/issues/1306)) ([5f78f69](https://github.com/MustardSeedNetworks/seed/commit/5f78f692dbce9b6077ef2d535aa81b963660557f))
* **e2e:** migrate 16 fragile getByText regexes to role=alert ([#1300](https://github.com/MustardSeedNetworks/seed/issues/1300)) ([45c4ace](https://github.com/MustardSeedNetworks/seed/commit/45c4ace1065e6d9a2f425f926ee3f2e1ff1b1a28))
* **e2e:** migrate 6 settings.spec.ts button-regex sites to testids ([#1310](https://github.com/MustardSeedNetworks/seed/issues/1310)) ([9e5b7a3](https://github.com/MustardSeedNetworks/seed/commit/9e5b7a37653cad38671a3042b31028506fb26c56))
* **e2e:** migrate seed auth specs from text-regex to role=alert ([#1301](https://github.com/MustardSeedNetworks/seed/issues/1301)) ([46f4409](https://github.com/MustardSeedNetworks/seed/commit/46f4409f16bbeb8694abef1184de00fde3b98cea))
* **e2e:** mock /api/auth/logout in Logout describe (real root cause) ([#1291](https://github.com/MustardSeedNetworks/seed/issues/1291)) ([b107b1b](https://github.com/MustardSeedNetworks/seed/commit/b107b1bd49fc534bc82404ff73508ef77e2abb1b))
* **e2e:** open profile dropdown before clicking header-logout ([#1285](https://github.com/MustardSeedNetworks/seed/issues/1285)) ([c64c807](https://github.com/MustardSeedNetworks/seed/commit/c64c80738a4b901f0ffef7e03c852f3aafee9c33))
* **e2e:** page-header-description testid, migrate 7 per-page specs ([#1302](https://github.com/MustardSeedNetworks/seed/issues/1302)) ([b53e033](https://github.com/MustardSeedNetworks/seed/commit/b53e033116d61c034f39f9cf970ec26582e7d6d1))
* **e2e:** replace all test.skip with loud expect-failures ([#1147](https://github.com/MustardSeedNetworks/seed/issues/1147)) ([937381e](https://github.com/MustardSeedNetworks/seed/commit/937381e7d2cf06be929bfc8e45704a94c7637b3a))
* **e2e:** Replace fragile .or() selector chains with stable data-testids ([#1151](https://github.com/MustardSeedNetworks/seed/issues/1151)) ([eb1e95f](https://github.com/MustardSeedNetworks/seed/commit/eb1e95f7b07671ab2048566d7c8fd13383bd5bef))
* **e2e:** rewrite smoke.spec.ts as a golden-path required-status gate ([#1295](https://github.com/MustardSeedNetworks/seed/issues/1295)) ([ab1dd08](https://github.com/MustardSeedNetworks/seed/commit/ab1dd08be31f17149687d2728e37326f1e7d54a9))
* **e2e:** stable selectors on dashboard + responsive specs ([#1287](https://github.com/MustardSeedNetworks/seed/issues/1287)) ([350426a](https://github.com/MustardSeedNetworks/seed/commit/350426a584a3ddce20dff491f8a04bb99d3e029b))
* **e2e:** testid on Thresholds/Discovery/DNS/Performance settings sections ([#1284](https://github.com/MustardSeedNetworks/seed/issues/1284)) ([fdb486b](https://github.com/MustardSeedNetworks/seed/commit/fdb486b084c5cd8cda6837996464e05849fd7707))
* **e2e:** tighten help-drawer backdrop test with stable testid ([#1299](https://github.com/MustardSeedNetworks/seed/issues/1299)) ([a906e39](https://github.com/MustardSeedNetworks/seed/commit/a906e397791618a5d6cfdd1c3f21d32b5fd82321))
* **e2e:** use storageState in auth-complete Logout describe ([cefd4a0](https://github.com/MustardSeedNetworks/seed/commit/cefd4a0237ddf6c6d8f618d43697abd9cb53c248))
* **e2e:** use storageState in auth-complete Logout describe ([#1283](https://github.com/MustardSeedNetworks/seed/issues/1283)) ([64730d3](https://github.com/MustardSeedNetworks/seed/commit/64730d321c5a18b0209391eb4078a14cf6b77d59))
* **e2e:** wifi-wired-fallback testid + replace fragile wifi-page selectors ([#1290](https://github.com/MustardSeedNetworks/seed/issues/1290)) ([c4333b8](https://github.com/MustardSeedNetworks/seed/commit/c4333b8a62f32bca53cc5e62c755be05e02dce82))
* **i18n:** add ES layout sanity e2e for overflow detection ([#1217](https://github.com/MustardSeedNetworks/seed/issues/1217)) ([35b8430](https://github.com/MustardSeedNetworks/seed/commit/35b843059cbad66e7dbc133726f71b05d1389257))
* **i18n:** port phase 6 language-switch e2e spec to seed ([#1215](https://github.com/MustardSeedNetworks/seed/issues/1215)) ([3a60a01](https://github.com/MustardSeedNetworks/seed/commit/3a60a015195e8b685f0dd6bb1642bd5ff905e8ab))


### Continuous Integration

* add JSON wire-casing ratchet gate (P8.1, ADR-0010) ([#1514](https://github.com/MustardSeedNetworks/seed/issues/1514)) ([52e6b4c](https://github.com/MustardSeedNetworks/seed/commit/52e6b4cd01c11b01f803ad8e595cd1b65f07ed87))
* block undefined design tokens in token-discipline guard ([#1264](https://github.com/MustardSeedNetworks/seed/issues/1264)) ([eadf33d](https://github.com/MustardSeedNetworks/seed/commit/eadf33dc03cf6fee8f04a759d9173f7e2086a947))
* document the gosec gate posture (gate=golangci-lint, standalone=SARIF only) ([#1548](https://github.com/MustardSeedNetworks/seed/issues/1548)) ([d824237](https://github.com/MustardSeedNetworks/seed/commit/d8242378d9013ec7d5d02fe42a51035caa0c0cf4))
* **e2e:** adopt Chromium + WebKit per E2E_CONVENTIONS ([#1148](https://github.com/MustardSeedNetworks/seed/issues/1148)) ([10ec72a](https://github.com/MustardSeedNetworks/seed/commit/10ec72a0f353de8e1b54ba79035d313adb71f2a2))
* **e2e:** bump workers to 4 + shard suite ×4 per browser (8 parallel jobs) ([#1286](https://github.com/MustardSeedNetworks/seed/issues/1286)) ([34b346e](https://github.com/MustardSeedNetworks/seed/commit/34b346e06650481867fa869c50a2def014a55dbb))
* **e2e:** finish multi-browser rollout for full e2e job ([#1180](https://github.com/MustardSeedNetworks/seed/issues/1180)) ([aca73a2](https://github.com/MustardSeedNetworks/seed/commit/aca73a25cef19d194bcea16e86556aaa8dab694f))
* **e2e:** gate ignoreHTTPSErrors to !CI per E2E_CONVENTIONS ([#1150](https://github.com/MustardSeedNetworks/seed/issues/1150)) ([3bccc55](https://github.com/MustardSeedNetworks/seed/commit/3bccc5528ad50ae4cc883689057f80845e6a10ab))
* **e2e:** promote full E2E suite to a blocking gate via CI Complete ([#1590](https://github.com/MustardSeedNetworks/seed/issues/1590)) ([1df9974](https://github.com/MustardSeedNetworks/seed/commit/1df9974ad352aa496f00f967f65b043dcc2b2601))
* **e2e:** rename matrix key project -&gt; browser for clarity ([#1238](https://github.com/MustardSeedNetworks/seed/issues/1238)) ([0c2a1bc](https://github.com/MustardSeedNetworks/seed/commit/0c2a1bc00cec7830223a42dcd9e7cde8fe423f58))
* **e2e:** shard browser tests by project; mark advisory tier non-blocking ([#1232](https://github.com/MustardSeedNetworks/seed/issues/1232)) ([b5f0bd6](https://github.com/MustardSeedNetworks/seed/commit/b5f0bd65c11b3428e2ae24c5efb9daba97ee7223))
* **governance:** exempt release-please PRs from human PR-body template ([#1741](https://github.com/MustardSeedNetworks/seed/issues/1741)) ([e083074](https://github.com/MustardSeedNetworks/seed/commit/e083074a5012085b678f451f8fa5a8c55dfbf5d0))
* make the frontend TypeScript check blocking ([#1547](https://github.com/MustardSeedNetworks/seed/issues/1547)) ([6081652](https://github.com/MustardSeedNetworks/seed/commit/6081652a6ba28a2316941c6e840b32c1be325636))
* **perf:** build UI once, add job timeouts, least-privilege ([#1733](https://github.com/MustardSeedNetworks/seed/issues/1733)) ([02e2a17](https://github.com/MustardSeedNetworks/seed/commit/02e2a17bc8015357b8a61ad16e8242ca17c8526f))
* **release-please:** honor pre-major bump config; force next release to 0.211.0 ([#1603](https://github.com/MustardSeedNetworks/seed/issues/1603)) ([d5a784e](https://github.com/MustardSeedNetworks/seed/commit/d5a784e68eeebf787004defecdf77c328249dcdc))
* **release:** bump goreleaser-cross + install arm64 libpcap from ubuntu-ports ([#1577](https://github.com/MustardSeedNetworks/seed/issues/1577)) ([2211195](https://github.com/MustardSeedNetworks/seed/commit/2211195f8a4893a39b3086745027f2df1a325b3f))
* **release:** drop macOS amd64 (Intel) build target ([#1579](https://github.com/MustardSeedNetworks/seed/issues/1579)) ([9eaa9d4](https://github.com/MustardSeedNetworks/seed/commit/9eaa9d474dbb04bd7d185ae72fc46a32acfa4c50))
* run gitleaks via the CLI instead of the licensed action ([#1552](https://github.com/MustardSeedNetworks/seed/issues/1552)) ([ce9b039](https://github.com/MustardSeedNetworks/seed/commit/ce9b039a80dce3fb03f57e7b1f63ce38d96e6028))
* **security:** add Semgrep SAST gate, pin curl|sh install ([#1737](https://github.com/MustardSeedNetworks/seed/issues/1737)) ([ecbc6ec](https://github.com/MustardSeedNetworks/seed/commit/ecbc6ec12d383d3e34fe9408f7d387d90308af9b)), closes [#1736](https://github.com/MustardSeedNetworks/seed/issues/1736)
* **setup-go:** persist Go build+module cache; document CGO strategy ([#1433](https://github.com/MustardSeedNetworks/seed/issues/1433)) ([f3cfa77](https://github.com/MustardSeedNetworks/seed/commit/f3cfa778ce555fc04169366c9ae2112b936fab1e))


### Miscellaneous

* **build:** remove Docker/GHCR publishing ([#1729](https://github.com/MustardSeedNetworks/seed/issues/1729)) ([513e1e0](https://github.com/MustardSeedNetworks/seed/commit/513e1e01d4291e13fa4e32231371644a26778e2e))
* **ci:** add filename-policy gate for decomposed packages ([#1617](https://github.com/MustardSeedNetworks/seed/issues/1617)) ([cd8642c](https://github.com/MustardSeedNetworks/seed/commit/cd8642ccea29b2324573d43447f2a2a2d8b8772b))
* **cleanup:** remove dead HTTP-redirector remnants ([#1621](https://github.com/MustardSeedNetworks/seed/issues/1621)) ([1fc1275](https://github.com/MustardSeedNetworks/seed/commit/1fc12751a4c548be59b7f21bc20708f31f95f22b))
* **deps:** always-latest toolchain sweep (lockstep with stem) ([#1687](https://github.com/MustardSeedNetworks/seed/issues/1687)) ([60b54c4](https://github.com/MustardSeedNetworks/seed/commit/60b54c415ab2a120a5c39a98b0a2838859086868))
* **deps:** bump @biomejs/biome 2.4.15 -&gt; 2.4.16 ([#1202](https://github.com/MustardSeedNetworks/seed/issues/1202)) ([2947044](https://github.com/MustardSeedNetworks/seed/commit/29470444910dbbebcbf07536cf85b7d605f91909))
* **deps:** bump Go to 1.26.4 (security) ([#1469](https://github.com/MustardSeedNetworks/seed/issues/1469)) ([d4d3c11](https://github.com/MustardSeedNetworks/seed/commit/d4d3c111ceb52497bfca1b94df8cbb0c5cc23eb6))
* **deps:** bump i18next 26.2.0 -&gt; 26.3.0 per always-latest policy ([#1187](https://github.com/MustardSeedNetworks/seed/issues/1187)) ([9acf789](https://github.com/MustardSeedNetworks/seed/commit/9acf78943ec8c28fc69ef6db83e97a5da6789bf5))
* **deps:** refresh go module graph ([#1690](https://github.com/MustardSeedNetworks/seed/issues/1690)) ([82144b5](https://github.com/MustardSeedNetworks/seed/commit/82144b5e5c5c479289df6b759aaedb3119509b06))
* **deps:** update frontend deps to latest + clear esbuild advisory ([#1666](https://github.com/MustardSeedNetworks/seed/issues/1666)) ([9d669bf](https://github.com/MustardSeedNetworks/seed/commit/9d669bfbc22b448c26986835c8f4e05f29ea2408))
* **deps:** update Go modules to latest ([#1667](https://github.com/MustardSeedNetworks/seed/issues/1667)) ([2153916](https://github.com/MustardSeedNetworks/seed/commit/21539163bc5ea64f432991a9b2c2b0d3b96f3477))
* **e2e:** delete 17 no-value tests + 1 fixme per per-test eval ([#1185](https://github.com/MustardSeedNetworks/seed/issues/1185)) ([03c1298](https://github.com/MustardSeedNetworks/seed/commit/03c1298f2214513f4be8a18dd259db1d49431a38))
* **github:** standardize repo governance ([#1689](https://github.com/MustardSeedNetworks/seed/issues/1689)) ([f409599](https://github.com/MustardSeedNetworks/seed/commit/f40959915e63522e426b5c60236794122085977e))
* **i18n:** promote check-keys.py unused-key check from warn to fail ([#1218](https://github.com/MustardSeedNetworks/seed/issues/1218)) ([68deaaf](https://github.com/MustardSeedNetworks/seed/commit/68deaaffdb85fcc0a6f9683985e9ed8ae7c17124))
* **license:** add license-key-circumvention clause to BUSL Additional Use Grant ([#1735](https://github.com/MustardSeedNetworks/seed/issues/1735)) ([e961114](https://github.com/MustardSeedNetworks/seed/commit/e96111461834308534e4712e5a5b4dd1586e9d23))
* **main:** release 0.197.1 ([#1145](https://github.com/MustardSeedNetworks/seed/issues/1145)) ([25bc3f8](https://github.com/MustardSeedNetworks/seed/commit/25bc3f815edafa9b1fbc701839a5aa09a3af5524))
* **main:** release 0.198.0 ([620cb87](https://github.com/MustardSeedNetworks/seed/commit/620cb87bea912d495188c2b466762a20403e803d))
* **main:** release 0.198.0 ([cecbf51](https://github.com/MustardSeedNetworks/seed/commit/cecbf514b1f21c7dadb460b210218975fc6d699f))
* **main:** release 0.199.0 ([#1188](https://github.com/MustardSeedNetworks/seed/issues/1188)) ([27e22db](https://github.com/MustardSeedNetworks/seed/commit/27e22dbbbb4455318d389cfec95f594ebd48130a))
* **main:** release 0.200.0 ([#1220](https://github.com/MustardSeedNetworks/seed/issues/1220)) ([6d878e2](https://github.com/MustardSeedNetworks/seed/commit/6d878e2231126c786770a551b331825ba5fb93ec))
* **main:** release 0.201.0 ([#1237](https://github.com/MustardSeedNetworks/seed/issues/1237)) ([33e2dc8](https://github.com/MustardSeedNetworks/seed/commit/33e2dc85fb7d7c1c444f0d5d98c02c29bbec71b9))
* **main:** release 0.201.1 ([#1241](https://github.com/MustardSeedNetworks/seed/issues/1241)) ([28be347](https://github.com/MustardSeedNetworks/seed/commit/28be347a89d81b8c7a18a17fb83d44c21f9e6aa8))
* **main:** release 0.201.2 ([#1244](https://github.com/MustardSeedNetworks/seed/issues/1244)) ([f361fbe](https://github.com/MustardSeedNetworks/seed/commit/f361fbe49741fdc5ce29580b46f9bbe0f5e6a11a))
* **main:** release 0.202.0 ([#1252](https://github.com/MustardSeedNetworks/seed/issues/1252)) ([d55e11d](https://github.com/MustardSeedNetworks/seed/commit/d55e11d7be0bea17b9aeb10730a75a01a8234b7e))
* **main:** release 0.202.1 ([#1259](https://github.com/MustardSeedNetworks/seed/issues/1259)) ([2f794bc](https://github.com/MustardSeedNetworks/seed/commit/2f794bc7b195dfa0d51adba83e1fc7ed513a1150))
* **main:** release 0.203.0 ([#1266](https://github.com/MustardSeedNetworks/seed/issues/1266)) ([e935879](https://github.com/MustardSeedNetworks/seed/commit/e93587925153bec6b715c4f6cd37bcb067294da2))
* **main:** release 0.204.0 ([#1275](https://github.com/MustardSeedNetworks/seed/issues/1275)) ([c9a1fc5](https://github.com/MustardSeedNetworks/seed/commit/c9a1fc5d76fde5ab9efad35b3c7f885296ea1906))
* **main:** release 0.205.0 ([#1279](https://github.com/MustardSeedNetworks/seed/issues/1279)) ([99fcc19](https://github.com/MustardSeedNetworks/seed/commit/99fcc199e0a0886e20159a70cf92d0f0f5972ef3))
* **main:** release 0.206.0 ([#1298](https://github.com/MustardSeedNetworks/seed/issues/1298)) ([5bd94bf](https://github.com/MustardSeedNetworks/seed/commit/5bd94bfd2138acc80b05f9cd7bf97cef73fc9a1f))
* **main:** release 0.207.0 ([#1331](https://github.com/MustardSeedNetworks/seed/issues/1331)) ([de6754c](https://github.com/MustardSeedNetworks/seed/commit/de6754c89f65e7ea050ae6e02966421ef0669644))
* **main:** release 0.208.0 ([#1400](https://github.com/MustardSeedNetworks/seed/issues/1400)) ([ecbfb93](https://github.com/MustardSeedNetworks/seed/commit/ecbfb9321608c549ac3a0ba0407fb685317b486f))
* **main:** release 0.209.0 ([#1409](https://github.com/MustardSeedNetworks/seed/issues/1409)) ([e936260](https://github.com/MustardSeedNetworks/seed/commit/e936260857d7f19c7f3084d3ac90c275a31cda26))
* **main:** release 0.210.0 ([#1576](https://github.com/MustardSeedNetworks/seed/issues/1576)) ([4bfa440](https://github.com/MustardSeedNetworks/seed/commit/4bfa4408a68d9182dd1c99b8721b4ccea25c081e))
* **main:** release 0.211.0 ([#1604](https://github.com/MustardSeedNetworks/seed/issues/1604)) ([dd6763a](https://github.com/MustardSeedNetworks/seed/commit/dd6763a5b53538c871a307955577242392361396))
* **main:** release 0.212.0 ([#1610](https://github.com/MustardSeedNetworks/seed/issues/1610)) ([8124e7a](https://github.com/MustardSeedNetworks/seed/commit/8124e7a537eb0acb7c2ccddd18bd44a19efba990))
* **main:** release 0.212.1 ([#1674](https://github.com/MustardSeedNetworks/seed/issues/1674)) ([33e4388](https://github.com/MustardSeedNetworks/seed/commit/33e4388b4faa927b72e176803f0271576c9fd848))
* **release-please:** sync version manifest to current release (0.210.0) ([#1601](https://github.com/MustardSeedNetworks/seed/issues/1601)) ([f0a4975](https://github.com/MustardSeedNetworks/seed/commit/f0a4975c8efb182b0ff7026a065117ebd2a4daf6))
* **release:** expose release train metadata ([#1693](https://github.com/MustardSeedNetworks/seed/issues/1693)) ([58c79fc](https://github.com/MustardSeedNetworks/seed/commit/58c79fc26b96d19c213afc4773dcf54e65d7212e))
* rename module path to the MustardSeedNetworks org ([#1551](https://github.com/MustardSeedNetworks/seed/issues/1551)) ([3b3ed98](https://github.com/MustardSeedNetworks/seed/commit/3b3ed985b7af9ef6be99b4de486e016dd68a16e3))
* **security:** add output-escaping/XSS regression gate ([#1225](https://github.com/MustardSeedNetworks/seed/issues/1225)) ([#1245](https://github.com/MustardSeedNetworks/seed/issues/1245)) ([6079e62](https://github.com/MustardSeedNetworks/seed/commit/6079e623e7adf5a4e29600d97c604e4584249d21))
* simplify local make system ([1fde493](https://github.com/MustardSeedNetworks/seed/commit/1fde493020b00afb41caa1bb666b49fcd0b42325))
* **test:** add libpcap-free 'make test-fast' inner-loop target ([#1519](https://github.com/MustardSeedNetworks/seed/issues/1519)) ([bb721f0](https://github.com/MustardSeedNetworks/seed/commit/bb721f0f95111e3c3a8c3bb8d63fd72fe5d39a21))
* **ui:** harmonize tsconfig layout, remove emitted vite.config.d.ts ([#1594](https://github.com/MustardSeedNetworks/seed/issues/1594)) ([c7eec34](https://github.com/MustardSeedNetworks/seed/commit/c7eec34920b533e05e48cee743cbd47f9c37b1a9))
* **ui:** replace eslint references with biome ([#1695](https://github.com/MustardSeedNetworks/seed/issues/1695)) ([139b5d5](https://github.com/MustardSeedNetworks/seed/commit/139b5d5a552aeda50cc6ec4721736ef7f835d297))
* **ui:** retire sync-shell — seed owns its shell files independently ([#1234](https://github.com/MustardSeedNetworks/seed/issues/1234)) ([270455a](https://github.com/MustardSeedNetworks/seed/commit/270455a9578669924d83383ecd683d77d9c75462))

## [0.212.1](https://github.com/MustardSeedNetworks/seed/compare/v0.212.0...v0.212.1) (2026-06-16)


### Features

* **ui:** per-item module accent colour in the sidebar (M1 follow-up) ([#1682](https://github.com/MustardSeedNetworks/seed/issues/1682)) ([2aa1f1c](https://github.com/MustardSeedNetworks/seed/commit/2aa1f1c730fd9da38315f6417dff246eee0d9558))


### Bug Fixes

* **ui:** close SEED_UI_ARCH_PLAN D-batch — distinct brand green (L1) + profile entry points (VL1) + on-brand AA (VL2) ([#1680](https://github.com/MustardSeedNetworks/seed/issues/1680)) ([af1e7d1](https://github.com/MustardSeedNetworks/seed/commit/af1e7d1496b965f3c507df7fa9cd6c8af3d7b35e))


### Code Refactoring

* **alerts:** relocate Alert/Rule/ListenerEvent rows to domain pkgs, make persistence-free (WS-B) ([#1676](https://github.com/MustardSeedNetworks/seed/issues/1676)) ([0323857](https://github.com/MustardSeedNetworks/seed/commit/0323857e9d56274430e766e76e3790415ed93b4a))
* **ci:** empty the json-casing baseline; exempt external adapters by marker (ADR-0010 revised) ([#1684](https://github.com/MustardSeedNetworks/seed/issues/1684)) ([1df12dd](https://github.com/MustardSeedNetworks/seed/commit/1df12dd6c5a80fd8a9ade6b746aea8aabbe0be66))
* **health:** make health surface persistence-free (WS-B) ([#1678](https://github.com/MustardSeedNetworks/seed/issues/1678)) ([3215b97](https://github.com/MustardSeedNetworks/seed/commit/3215b97f13640d680083445865add9d5b27fcd16))
* **polling:** relocate PollingTarget to domain pkg + orchestrator ports, make persistence-free (WS-B) ([#1675](https://github.com/MustardSeedNetworks/seed/issues/1675)) ([74c4162](https://github.com/MustardSeedNetworks/seed/commit/74c4162e637d459ad2be551b13e49e0489796b2c))
* **probe:** narrow persistence port to domain types (WS-B1) ([#1672](https://github.com/MustardSeedNetworks/seed/issues/1672)) ([e07d928](https://github.com/MustardSeedNetworks/seed/commit/e07d9285c75763bdd12bc59b3c59f10a06b6a4bb))
* **retention:** relocate rollup SQL adapters to internal/database (WS-B5) ([#1677](https://github.com/MustardSeedNetworks/seed/issues/1677)) ([7370c51](https://github.com/MustardSeedNetworks/seed/commit/7370c515dfd01046fd9c666a4a9a2c73c1edca34))
* **topology:** relocate row types to domain pkgs, make persistence-free (WS-B) ([#1673](https://github.com/MustardSeedNetworks/seed/issues/1673)) ([e768fcc](https://github.com/MustardSeedNetworks/seed/commit/e768fcc7b884fd387b87faf46a799ca4740f7256))
* **ui:** function-first sidebar nav IA, retire botanical metaphor (M1, [#1452](https://github.com/MustardSeedNetworks/seed/issues/1452)) ([#1681](https://github.com/MustardSeedNetworks/seed/issues/1681)) ([546d937](https://github.com/MustardSeedNetworks/seed/commit/546d93724dd5f26a7ba984b32a0923bc61fe1ff2))


### Documentation

* **adr-0010:** revise to pure boundary mapping — wire is 100% camelCase, no exceptions ([#1683](https://github.com/MustardSeedNetworks/seed/issues/1683)) ([0259e3d](https://github.com/MustardSeedNetworks/seed/commit/0259e3d39c94e60887446307f33487e02fc6cde1))
* **ws-b:** close B3 — identity is the documented ADR-0024 exception ([#1679](https://github.com/MustardSeedNetworks/seed/issues/1679)) ([2bd9ab6](https://github.com/MustardSeedNetworks/seed/commit/2bd9ab6ccde0436c13ec38c172e5f3525723cb9f))


### Miscellaneous

* **deps:** always-latest toolchain sweep (lockstep with stem) ([#1687](https://github.com/MustardSeedNetworks/seed/issues/1687)) ([60b54c4](https://github.com/MustardSeedNetworks/seed/commit/60b54c415ab2a120a5c39a98b0a2838859086868))
* **deps:** refresh go module graph ([#1690](https://github.com/MustardSeedNetworks/seed/issues/1690)) ([82144b5](https://github.com/MustardSeedNetworks/seed/commit/82144b5e5c5c479289df6b759aaedb3119509b06))
* **github:** standardize repo governance ([#1689](https://github.com/MustardSeedNetworks/seed/issues/1689)) ([f409599](https://github.com/MustardSeedNetworks/seed/commit/f40959915e63522e426b5c60236794122085977e))
* **release:** expose release train metadata ([#1693](https://github.com/MustardSeedNetworks/seed/issues/1693)) ([58c79fc](https://github.com/MustardSeedNetworks/seed/commit/58c79fc26b96d19c213afc4773dcf54e65d7212e))
* **ui:** replace eslint references with biome ([#1695](https://github.com/MustardSeedNetworks/seed/issues/1695)) ([139b5d5](https://github.com/MustardSeedNetworks/seed/commit/139b5d5a552aeda50cc6ec4721736ef7f835d297))

## [0.212.0](https://github.com/MustardSeedNetworks/seed/compare/v0.211.0...v0.212.0) (2026-06-13)


### ⚠ BREAKING CHANGES

* **probe:** the health-check run/settings/anomalies endpoints moved from /telemetry/health-checks/* to /telemetry/probes/*. Pre-alpha, no compat.
* **probe:** /run response drops the unrendered CustomTestResult fields (security headers, redirect chains, body-match, per-endpoint vertical detail that was never populated). Pre-alpha, no compat.
* **health:** delete the dead health_check_results read-path (ADR-0026) ([#1636](https://github.com/MustardSeedNetworks/seed/issues/1636))

### Features

* **anomaly:** add error severity to the four-level ladder (ADR-0021 ph5) ([#1637](https://github.com/MustardSeedNetworks/seed/issues/1637)) ([5127ca0](https://github.com/MustardSeedNetworks/seed/commit/5127ca0fe53a59bd36e1b86aab2f2a544f872bc1))
* **anomaly:** daily-rollup census of the anomaly store (ADR-0028) ([#1650](https://github.com/MustardSeedNetworks/seed/issues/1650)) ([97aab3e](https://github.com/MustardSeedNetworks/seed/commit/97aab3ec2598a3ceb9d8976746dcf7483b058041))
* **anomaly:** persist the anomaly engine in SQL (ADR-0021 phase 1) ([#1629](https://github.com/MustardSeedNetworks/seed/issues/1629)) ([83f2ce4](https://github.com/MustardSeedNetworks/seed/commit/83f2ce46eeebf55335c3de548117dc0ca7e71527))
* **anomaly:** persist the Wi-Fi anomaly stream + load-on-start (ADR-0021 phase 3) ([#1632](https://github.com/MustardSeedNetworks/seed/issues/1632)) ([d24f896](https://github.com/MustardSeedNetworks/seed/commit/d24f896670a1c62cd4d19e1522cf3e14af3f9978))
* **anomaly:** probe is the active-monitoring anomaly producer (ADR-0025) ([#1635](https://github.com/MustardSeedNetworks/seed/issues/1635)) ([500c890](https://github.com/MustardSeedNetworks/seed/commit/500c8902a7ecfeb51ea49a71e8b8b8665d9507d7))
* **anomaly:** re-derive catalog-static impact/followUps on store read (ADR-0029) ([#1653](https://github.com/MustardSeedNetworks/seed/issues/1653)) ([be81b0d](https://github.com/MustardSeedNetworks/seed/commit/be81b0db76e31a7fccc749b0cc9b58a0f5bf3e56))
* **anomaly:** resolve probe anomalies immediately on a clean result ([#1638](https://github.com/MustardSeedNetworks/seed/issues/1638)) ([1365e9a](https://github.com/MustardSeedNetworks/seed/commit/1365e9a1b154a45c59ea1f9036e2fdf7af115957))
* **anomaly:** TTL-purge resolved anomalies in retention (ADR-0021 phase 2) ([#1630](https://github.com/MustardSeedNetworks/seed/issues/1630)) ([0ca47d7](https://github.com/MustardSeedNetworks/seed/commit/0ca47d7566e978a421b7189b3341a458dfea089e))
* **probe:** add eight health-check vertical checkers (ADR-0027 P1) ([#1641](https://github.com/MustardSeedNetworks/seed/issues/1641)) ([99649e5](https://github.com/MustardSeedNetworks/seed/commit/99649e5c55185c3ea511677401edc01a480afb7a))
* **probe:** detect TLS certificate expiry as a probe anomaly ([#1639](https://github.com/MustardSeedNetworks/seed/issues/1639)) ([a93cac5](https://github.com/MustardSeedNetworks/seed/commit/a93cac5fd260315b5fdd6009dcf7f95cfb0cff20))
* **probe:** enrich HTTP/HTTPS checker with per-phase timings and cert summary (ADR-0027 P3a) ([#1643](https://github.com/MustardSeedNetworks/seed/issues/1643)) ([94c47ab](https://github.com/MustardSeedNetworks/seed/commit/94c47ab9a20b901c8e02d5270a980f218d6f7977))
* **probe:** make the probes table store-of-record for health-check settings (ADR-0027 P2) ([#1642](https://github.com/MustardSeedNetworks/seed/issues/1642)) ([b37fe80](https://github.com/MustardSeedNetworks/seed/commit/b37fe8024b75c2398652c2376d78daeafae67de2))
* **probe:** rename health-check transport to /telemetry/probes/* (ADR-0027 P5) ([#1645](https://github.com/MustardSeedNetworks/seed/issues/1645)) ([8296cc2](https://github.com/MustardSeedNetworks/seed/commit/8296cc2a64645ae94cf38859b701da4270d6a873))
* **probe:** run health checks through the probe engine; delete the legacy stack (ADR-0027 P3+P4) ([#1644](https://github.com/MustardSeedNetworks/seed/issues/1644)) ([15bf342](https://github.com/MustardSeedNetworks/seed/commit/15bf3423b4bcb45636578cae5f291d5449d5efd8))
* **ui:** add RequireRole/RequireAdmin gate + hide user mgmt from non-admins ([#1254](https://github.com/MustardSeedNetworks/seed/issues/1254)) ([#1586](https://github.com/MustardSeedNetworks/seed/issues/1586)) ([0ee5694](https://github.com/MustardSeedNetworks/seed/commit/0ee569495c9e1ea2efbd41a5c6b7ff3207d24cde))


### Bug Fixes

* **api:** require operator role on persistent-write routes ([#1631](https://github.com/MustardSeedNetworks/seed/issues/1631)) ([fc7e3f5](https://github.com/MustardSeedNetworks/seed/commit/fc7e3f5e2bb3d6af97652e74f45198c2509546ae))
* **database:** de-collide anomaly census test fixtures (flaky) ([#1670](https://github.com/MustardSeedNetworks/seed/issues/1670)) ([c6414cd](https://github.com/MustardSeedNetworks/seed/commit/c6414cd709511719595dce59560ccca8cffddd7b))
* **probe:** seed factory health-check targets on first run ([#1646](https://github.com/MustardSeedNetworks/seed/issues/1646)) ([4283b6e](https://github.com/MustardSeedNetworks/seed/commit/4283b6e228851c4e201db7799c556be1c4de49a1))


### Code Refactoring

* **anomaly:** converge producers onto one server-owned engine (ADR-0029 P2+P3) ([#1652](https://github.com/MustardSeedNetworks/seed/issues/1652)) ([58007b4](https://github.com/MustardSeedNetworks/seed/commit/58007b4c36b3bbb011712901f52ed178b2aac6c8))
* **anomaly:** delete bespoke health detector, read unified store (ADR-0021 phase 4) ([#1633](https://github.com/MustardSeedNetworks/seed/issues/1633)) ([438e3d1](https://github.com/MustardSeedNetworks/seed/commit/438e3d1b7dbb8256ce2cf31c60fde2485d9ca627))
* **anomaly:** source on detection + source-scoped prune (ADR-0029 P1) ([#1651](https://github.com/MustardSeedNetworks/seed/issues/1651)) ([21dc576](https://github.com/MustardSeedNetworks/seed/commit/21dc576d5cdc573ce64128230615175278bff469))
* **api:** clean-hexagonal alerts retrofit (ADR-0020) ([#1612](https://github.com/MustardSeedNetworks/seed/issues/1612)) ([412e2b9](https://github.com/MustardSeedNetworks/seed/commit/412e2b984f715a861dd992b5bc99ea551235b4cc))
* **api:** clean-hexagonal discovery retrofit (ADR-0020) ([#1616](https://github.com/MustardSeedNetworks/seed/issues/1616)) ([6d0c035](https://github.com/MustardSeedNetworks/seed/commit/6d0c0352bfc159ade52df7b2a2c19244e6864cb7))
* **api:** clean-hexagonal health-monitoring retrofit (ADR-0020) ([#1618](https://github.com/MustardSeedNetworks/seed/issues/1618)) ([4678697](https://github.com/MustardSeedNetworks/seed/commit/46786970f84b34681749630cd53373144ead5258))
* **api:** clean-hexagonal network exemplar + ADR-0020 ([#1611](https://github.com/MustardSeedNetworks/seed/issues/1611)) ([dbaf8dc](https://github.com/MustardSeedNetworks/seed/commit/dbaf8dcac55b6805b00fa5695293ef8bac1005f4))
* **api:** clean-hexagonal profiles retrofit (ADR-0020) ([#1614](https://github.com/MustardSeedNetworks/seed/issues/1614)) ([b5516b2](https://github.com/MustardSeedNetworks/seed/commit/b5516b2267fce5a8a8508ea9a6059c4b3c62767b))
* **api:** clean-hexagonal settings retrofit (ADR-0020) ([#1613](https://github.com/MustardSeedNetworks/seed/issues/1613)) ([5d98097](https://github.com/MustardSeedNetworks/seed/commit/5d980976222a0ed2aad5ce459c7eb85cb4ec70b6))
* **api:** clean-hexagonal wifi retrofit (ADR-0020) ([#1615](https://github.com/MustardSeedNetworks/seed/issues/1615)) ([e903744](https://github.com/MustardSeedNetworks/seed/commit/e90374445d7b1eb66b2d1cb91cc40e9b6319973d))
* **api:** delete ServiceContainer, flatten services onto Server (D1) ([#1627](https://github.com/MustardSeedNetworks/seed/issues/1627)) ([feb198e](https://github.com/MustardSeedNetworks/seed/commit/feb198e3df9db18ebb83aa497535f550f8d18fc2))
* **api:** extract drainJobSubstrate + test the shutdown drain ([#1628](https://github.com/MustardSeedNetworks/seed/issues/1628)) ([1b8d2cf](https://github.com/MustardSeedNetworks/seed/commit/1b8d2cf5c69833b0152a44b734b41b8aeb73c213))
* **api:** finish the profiles handler strangle (ADR-0020, WS-A11c) ([#1669](https://github.com/MustardSeedNetworks/seed/issues/1669)) ([c92f82b](https://github.com/MustardSeedNetworks/seed/commit/c92f82b865c1881b4dda210bef3ab07c0f81e657))
* **api:** route handler license reads through s.licenseManager() (D1 prep) ([#1626](https://github.com/MustardSeedNetworks/seed/issues/1626)) ([54318de](https://github.com/MustardSeedNetworks/seed/commit/54318de5ef736edddf58b1776f736ca05d14f787))
* **api:** route the config-read/write residuals through use-cases (ADR-0020, WS-A11a) ([#1665](https://github.com/MustardSeedNetworks/seed/issues/1665)) ([50d92e5](https://github.com/MustardSeedNetworks/seed/commit/50d92e5a89cc4ba7ef10db8691edbd3876bcf462))
* **api:** strangle alert inbox into a use-case (ADR-0020, WS-A8) ([#1662](https://github.com/MustardSeedNetworks/seed/issues/1662)) ([c25d4cf](https://github.com/MustardSeedNetworks/seed/commit/c25d4cf20fe0f1db1dfe8c8e443f42996e5a209d))
* **api:** strangle config backup/restore into a use-case (ADR-0020, WS-A9) ([#1663](https://github.com/MustardSeedNetworks/seed/issues/1663)) ([5460177](https://github.com/MustardSeedNetworks/seed/commit/54601779883293399a0472a98be3e78463b0f799))
* **api:** strangle device-discovery settings into a use-case (ADR-0020, WS-A1) ([#1655](https://github.com/MustardSeedNetworks/seed/issues/1655)) ([f39f91e](https://github.com/MustardSeedNetworks/seed/commit/f39f91e45d81fd13f26758f52d0a366edd1e3220))
* **api:** strangle diagnostic export into a use-case (ADR-0020, WS-A10) ([#1664](https://github.com/MustardSeedNetworks/seed/issues/1664)) ([b1774de](https://github.com/MustardSeedNetworks/seed/commit/b1774de2d1963efa22e21511783cc7d617808ac8))
* **api:** strangle engine-status into a use-case over the engine registry (ADR-0020) ([#1625](https://github.com/MustardSeedNetworks/seed/issues/1625)) ([1f2c242](https://github.com/MustardSeedNetworks/seed/commit/1f2c242a6af96780696974bf9dd2e212fff5265b))
* **api:** strangle health-checks settings into a use-case (ADR-0020, WS-A4) ([#1658](https://github.com/MustardSeedNetworks/seed/issues/1658)) ([6967217](https://github.com/MustardSeedNetworks/seed/commit/696721726d007f55b6a596b86e7f2ecfbc581a4e))
* **api:** strangle identity (users/oauth/tokens) into use-cases over repository ports (C4) ([#1624](https://github.com/MustardSeedNetworks/seed/issues/1624)) ([8c335f8](https://github.com/MustardSeedNetworks/seed/commit/8c335f82a8396e0ed5242f873a8a37abc6d0db58))
* **api:** strangle main settings into a use-case (ADR-0020, WS-A2) ([#1656](https://github.com/MustardSeedNetworks/seed/issues/1656)) ([c9f16ce](https://github.com/MustardSeedNetworks/seed/commit/c9f16cefacc7415254b49c5c3894e3a0b8ce950e))
* **api:** strangle polling-targets CRUD into a use-case (ADR-0020, WS-A7) ([#1661](https://github.com/MustardSeedNetworks/seed/issues/1661)) ([3640352](https://github.com/MustardSeedNetworks/seed/commit/364035220a43b59357a5716e12bf514aae3f9a6a))
* **api:** strangle security settings into a use-case + fix SNMP deadlock (ADR-0020, WS-A3) ([#1657](https://github.com/MustardSeedNetworks/seed/issues/1657)) ([7146550](https://github.com/MustardSeedNetworks/seed/commit/714655090163ec6fe53fd43e9c97cc94ff479929))
* **api:** strangle the log query into a use-case (ADR-0020, WS-A11b) ([#1668](https://github.com/MustardSeedNetworks/seed/issues/1668)) ([9e22a05](https://github.com/MustardSeedNetworks/seed/commit/9e22a0516eea99a31ed116b895b4824f9f3f7f18))
* **api:** strangle topology read endpoints into a use-case (ADR-0020, WS-A6) ([#1660](https://github.com/MustardSeedNetworks/seed/issues/1660)) ([b306028](https://github.com/MustardSeedNetworks/seed/commit/b30602829e09df79d561e39fedb0a3dffd7abade))
* **api:** strangle update handlers into internal/update/lifecycle (C3) ([#1620](https://github.com/MustardSeedNetworks/seed/issues/1620)) ([decba0c](https://github.com/MustardSeedNetworks/seed/commit/decba0c78f65dc2522fcfe6e5148cefe386304fa))
* **api:** strangle vulnerability-scanner settings into the security use-case (ADR-0020, WS-A5) ([#1659](https://github.com/MustardSeedNetworks/seed/issues/1659)) ([1d0d33e](https://github.com/MustardSeedNetworks/seed/commit/1d0d33edf428950482953cec542b4bb9b7c7299f))
* **config:** reject plaintext credentials, delete legacy v0/JWT path ([#1623](https://github.com/MustardSeedNetworks/seed/issues/1623)) ([05350bf](https://github.com/MustardSeedNetworks/seed/commit/05350bfbece01b143d7f7fde135fa52249d6bc6e))
* **health:** delete the dead health_check_results read-path (ADR-0026) ([#1636](https://github.com/MustardSeedNetworks/seed/issues/1636)) ([ded0f2b](https://github.com/MustardSeedNetworks/seed/commit/ded0f2bd43ee077374a9bb5322a4f4413782bf37))
* **paths:** drop legacy config-name fallback and dead DetectLegacyConfig ([#1609](https://github.com/MustardSeedNetworks/seed/issues/1609)) ([7b0c6f9](https://github.com/MustardSeedNetworks/seed/commit/7b0c6f926416c2dd9ee054497d6ee64785b0c609))


### Documentation

* **adr:** ADR-0021 persist anomaly engine in SQL + converge all sources ([#1619](https://github.com/MustardSeedNetworks/seed/issues/1619)) ([d2d367a](https://github.com/MustardSeedNetworks/seed/commit/d2d367a67f0e95302d593ad65e0da8b4c3f7628f))
* **adr:** design daily rollups for the anomaly store (ADR-0028) ([#1649](https://github.com/MustardSeedNetworks/seed/issues/1649)) ([1150b81](https://github.com/MustardSeedNetworks/seed/commit/1150b8144ff471aa7534648dbf8172c3ba5baea6))
* **adr:** hygiene pass — honest statuses + two as-built ADRs ([#1622](https://github.com/MustardSeedNetworks/seed/issues/1622)) ([db669f7](https://github.com/MustardSeedNetworks/seed/commit/db669f7615fe7082a8d2b9de875475178d8ee492))
* **adr:** probe is the active-monitoring anomaly source (ADR-0025) ([#1634](https://github.com/MustardSeedNetworks/seed/issues/1634)) ([58370b8](https://github.com/MustardSeedNetworks/seed/commit/58370b8128df232344cd26beb435f06645160c9e))
* **adr:** scope migrating health-checks onto probe, then renaming (ADR-0027) ([#1640](https://github.com/MustardSeedNetworks/seed/issues/1640)) ([a7da0da](https://github.com/MustardSeedNetworks/seed/commit/a7da0da7a4522dd7b37e2f18c41a754b3c57026b))
* **architecture:** add the architecture completion plan (no-shortcuts strangle finish) ([#1654](https://github.com/MustardSeedNetworks/seed/issues/1654)) ([4b189f1](https://github.com/MustardSeedNetworks/seed/commit/4b189f12644392cad33446086d1854d55eed326a))


### Miscellaneous

* **ci:** add filename-policy gate for decomposed packages ([#1617](https://github.com/MustardSeedNetworks/seed/issues/1617)) ([cd8642c](https://github.com/MustardSeedNetworks/seed/commit/cd8642ccea29b2324573d43447f2a2a2d8b8772b))
* **cleanup:** remove dead HTTP-redirector remnants ([#1621](https://github.com/MustardSeedNetworks/seed/issues/1621)) ([1fc1275](https://github.com/MustardSeedNetworks/seed/commit/1fc12751a4c548be59b7f21bc20708f31f95f22b))
* **deps:** update frontend deps to latest + clear esbuild advisory ([#1666](https://github.com/MustardSeedNetworks/seed/issues/1666)) ([9d669bf](https://github.com/MustardSeedNetworks/seed/commit/9d669bfbc22b448c26986835c8f4e05f29ea2408))
* **deps:** update Go modules to latest ([#1667](https://github.com/MustardSeedNetworks/seed/issues/1667)) ([2153916](https://github.com/MustardSeedNetworks/seed/commit/21539163bc5ea64f432991a9b2c2b0d3b96f3477))

## [0.211.0](https://github.com/MustardSeedNetworks/seed/compare/v0.210.0...v0.211.0) (2026-06-09)


### ⚠ BREAKING CHANGES

* the SSO config API (/api/v1 sso update) and the CVE-database file format now use camelCase keys (clientId, clientSecret, redirectUrl, tenantId, cvssScore, lastUpdated) instead of snake_case. Pre-1.0, no external consumers.
* **api:** the MFA (/api/v1 mfa) and auth-login responses now use camelCase json keys (totpEnabled, provisioningUri, qrCodePngBase64, mfaRequired, mfaToken, etc.) instead of snake_case. Pre-1.0, no external consumers; the bundled UI is updated in lockstep.
* **api:** the logs (/api logs query + stats), profiles (/api profiles), and config-version/restore APIs now use camelCase json keys (requestId, durationMs, totalCount, byLevel, isDefault, needsMigration, backupName, etc.) instead of snake_case. Pre-1.0, no external consumers; the bundled UI is updated in lockstep.
* **discovery:** the network problem-detection API (/api problem + network-problems responses) now uses camelCase json keys (deviceId, bySeverity, signalDbm, interfaceErrors, scanDurationMs, etc.) instead of snake_case. Pre-1.0, no external consumers; the bundled UI is updated in lockstep via regenerated types.
* **discovery:** the wi-fi discovery API (/api/v1/wifi discovery responses) now uses camelCase json keys (isHidden, securityType, frequencyMhz, signalDbm, etc.) instead of snake_case. Pre-1.0, no external consumers; the bundled UI is updated in lockstep via regenerated types.

### Features

* **discovery:** embed ieee oui registry as single source, drop hardcoded maps ([#1591](https://github.com/MustardSeedNetworks/seed/issues/1591)) ([18cc72b](https://github.com/MustardSeedNetworks/seed/commit/18cc72b7b54adfa27b523d4b4d584a4d2d05118c))


### Bug Fixes

* **auth:** stop a late mount /status probe from clobbering a completed login ([#1598](https://github.com/MustardSeedNetworks/seed/issues/1598)) ([cc43f4a](https://github.com/MustardSeedNetworks/seed/commit/cc43f4a86933502bcaa71a1eedb40be194f1761b))
* **ui:** suppress node dep0205 build warning ([e3dadd7](https://github.com/MustardSeedNetworks/seed/commit/e3dadd74db4be15a8228a5129e0a8d7c535e04df))


### Performance Improvements

* **ui:** split vendor chunks, add modern build target + analyzer ([#1599](https://github.com/MustardSeedNetworks/seed/issues/1599)) ([f451a70](https://github.com/MustardSeedNetworks/seed/commit/f451a70af38814f805ed97f7dc6846887fb3f723))


### Code Refactoring

* **api:** camelcase the logs, profiles, and config-version apis (no grandfathering) ([#1606](https://github.com/MustardSeedNetworks/seed/issues/1606)) ([865fc78](https://github.com/MustardSeedNetworks/seed/commit/865fc78f29faa791ec92a20510a803f67a1a9c2f))
* **api:** camelcase the mfa + auth-login apis (no grandfathering) ([#1607](https://github.com/MustardSeedNetworks/seed/issues/1607)) ([bac77f5](https://github.com/MustardSeedNetworks/seed/commit/bac77f5c947b772755fb373b79aea948dcd21462))
* **api:** drop redundant in-handler method guards (registry is authoritative) ([#1597](https://github.com/MustardSeedNetworks/seed/issues/1597)) ([2abceb3](https://github.com/MustardSeedNetworks/seed/commit/2abceb33e30ec293007039cae1b14c4c159d9059))
* camelcase the sso-config + cve-db apis; finish OUR de-grandfathering ([#1608](https://github.com/MustardSeedNetworks/seed/issues/1608)) ([e072884](https://github.com/MustardSeedNetworks/seed/commit/e0728848990f356d9a4c085113cf6df677adb746))
* **discovery:** camelcase the problem-detection api (no grandfathering) ([#1605](https://github.com/MustardSeedNetworks/seed/issues/1605)) ([5aff651](https://github.com/MustardSeedNetworks/seed/commit/5aff651975a10b85fec246dbf2a7820a0966ba16))
* **discovery:** drive Engine collectors through ports (adr-0018) ([#1592](https://github.com/MustardSeedNetworks/seed/issues/1592)) ([9edde7b](https://github.com/MustardSeedNetworks/seed/commit/9edde7b6031041b66b59506e56cfe25870684934))
* **discovery:** extract name/identity resolution to resolve leaf (adr-0018) ([#1589](https://github.com/MustardSeedNetworks/seed/issues/1589)) ([a874afd](https://github.com/MustardSeedNetworks/seed/commit/a874afd779d066ecf507d0130db5d2f8da3e3eba))
* **discovery:** relocate bluetooth collector to enumerate stage (adr-0018) ([#1595](https://github.com/MustardSeedNetworks/seed/issues/1595)) ([4933b79](https://github.com/MustardSeedNetworks/seed/commit/4933b79351872eba417584471a1e8c6d73b37ddb))
* **discovery:** relocate port-scan leaf to fingerprint stage (adr-0018) ([#1587](https://github.com/MustardSeedNetworks/seed/issues/1587)) ([e598809](https://github.com/MustardSeedNetworks/seed/commit/e5988094e2e6458f276cda5bcb172a8a63ccacc7))
* **discovery:** relocate wi-fi collector to enumerate + camelcase the wi-fi api (adr-0018) ([#1596](https://github.com/MustardSeedNetworks/seed/issues/1596)) ([6d2f3d8](https://github.com/MustardSeedNetworks/seed/commit/6d2f3d8a83198da719bdd4d4f6b6339cb8ea3398))
* **discovery:** relocate wired+service collector to enumerate stage (adr-0018) ([#1600](https://github.com/MustardSeedNetworks/seed/issues/1600)) ([9139cbe](https://github.com/MustardSeedNetworks/seed/commit/9139cbe31b746e1cc01d445263cec29284bf8737))
* **ui:** decompose app.tsx god component into AppShell + useAppOrchestration (b1) ([#1578](https://github.com/MustardSeedNetworks/seed/issues/1578)) ([c58408d](https://github.com/MustardSeedNetworks/seed/commit/c58408d817a8cd8d2496b57e4159dc6b3a9fd58c))
* **ui:** replace HeaderBar inline SVGs with lucide icons (m2) ([#1582](https://github.com/MustardSeedNetworks/seed/issues/1582)) ([3932184](https://github.com/MustardSeedNetworks/seed/commit/39321848d97bb60858b001c31b05e7a4e19e2f67))
* **ui:** single canonical SeedLogo brand mark (m3) ([#1580](https://github.com/MustardSeedNetworks/seed/issues/1580)) ([90663a6](https://github.com/MustardSeedNetworks/seed/commit/90663a68e3e35ef516aa645ca25ad61d963cfb46))


### Documentation

* **ui:** add STATE.md state-placement guide (l2) ([#1583](https://github.com/MustardSeedNetworks/seed/issues/1583)) ([02f995c](https://github.com/MustardSeedNetworks/seed/commit/02f995c5b0ad82ea767ffce85abc684099ad863d))


### Tests

* **auth:** lock the first-run no-usable-default-password invariant ([#1242](https://github.com/MustardSeedNetworks/seed/issues/1242)) ([#1585](https://github.com/MustardSeedNetworks/seed/issues/1585)) ([322c902](https://github.com/MustardSeedNetworks/seed/commit/322c902a9ea9877b7865ca2cfdac926665d6ec2b))
* **auth:** pin the CSRF exempt-list with a coverage gate ([#1223](https://github.com/MustardSeedNetworks/seed/issues/1223)) ([#1584](https://github.com/MustardSeedNetworks/seed/issues/1584)) ([ddb05de](https://github.com/MustardSeedNetworks/seed/commit/ddb05dece69e7e5c63a0fc7ef6ea6282412eb19c))
* **e2e:** fix rotating post-login dashboard flake in auth-complete ([#1588](https://github.com/MustardSeedNetworks/seed/issues/1588)) ([d7689b9](https://github.com/MustardSeedNetworks/seed/commit/d7689b93b0d0b65eb28e8ea5742578c88571449a))


### Continuous Integration

* **e2e:** promote full E2E suite to a blocking gate via CI Complete ([#1590](https://github.com/MustardSeedNetworks/seed/issues/1590)) ([1df9974](https://github.com/MustardSeedNetworks/seed/commit/1df9974ad352aa496f00f967f65b043dcc2b2601))
* **release-please:** honor pre-major bump config; force next release to 0.211.0 ([#1603](https://github.com/MustardSeedNetworks/seed/issues/1603)) ([d5a784e](https://github.com/MustardSeedNetworks/seed/commit/d5a784e68eeebf787004defecdf77c328249dcdc))
* **release:** drop macOS amd64 (Intel) build target ([#1579](https://github.com/MustardSeedNetworks/seed/issues/1579)) ([9eaa9d4](https://github.com/MustardSeedNetworks/seed/commit/9eaa9d474dbb04bd7d185ae72fc46a32acfa4c50))


### Miscellaneous

* **release-please:** sync version manifest to current release (0.210.0) ([#1601](https://github.com/MustardSeedNetworks/seed/issues/1601)) ([f0a4975](https://github.com/MustardSeedNetworks/seed/commit/f0a4975c8efb182b0ff7026a065117ebd2a4daf6))
* **ui:** harmonize tsconfig layout, remove emitted vite.config.d.ts ([#1594](https://github.com/MustardSeedNetworks/seed/issues/1594)) ([c7eec34](https://github.com/MustardSeedNetworks/seed/commit/c7eec34920b533e05e48cee743cbd47f9c37b1a9))

## [0.210.0](https://github.com/MustardSeedNetworks/seed/compare/v0.209.0...v0.210.0) (2026-06-08)


### Features

* **license:** replace forgeable rotor cipher with Ed25519-signed tokens ([#1575](https://github.com/MustardSeedNetworks/seed/issues/1575)) ([bb70f10](https://github.com/MustardSeedNetworks/seed/commit/bb70f10f3d0450c72cc13cd94b6538224ec19ad7))

## [0.209.0](https://github.com/MustardSeedNetworks/seed/compare/v0.208.0...v0.209.0) (2026-06-08)


### Features

* **anomaly:** general network-anomaly engine + data-driven catalog (W4a) ([#1531](https://github.com/MustardSeedNetworks/seed/issues/1531)) ([37ebd31](https://github.com/MustardSeedNetworks/seed/commit/37ebd31ce9bfb45ab34fc62df1aa46cd3193473b))
* **api:** add unified job runner HTTP surface (ADR-0005) ([#1468](https://github.com/MustardSeedNetworks/seed/issues/1468)) ([5c36baf](https://github.com/MustardSeedNetworks/seed/commit/5c36baf1f8bc7359b5551843a5ec79400d409ca6))
* **api:** capability manifest + /__capabilities + route-policy CI gate ([#1412](https://github.com/MustardSeedNetworks/seed/issues/1412)) ([80202b2](https://github.com/MustardSeedNetworks/seed/commit/80202b23a26262c4fe508c03a9f65ff48ef896a0))
* **api:** capability registry + convert Canopy routes (Phase 1) ([#1406](https://github.com/MustardSeedNetworks/seed/issues/1406)) ([7b5dfc9](https://github.com/MustardSeedNetworks/seed/commit/7b5dfc990e223a785c9c2b46c141cfbb94f05ef0))
* **api:** convert Roots/Harvest/Topology/API-token routes to registry ([#1407](https://github.com/MustardSeedNetworks/seed/issues/1407)) ([d9a0dda](https://github.com/MustardSeedNetworks/seed/commit/d9a0dda9048470955af04021c039c656caedff60))
* **api:** convert SAP + Shell routes to registry ([#1410](https://github.com/MustardSeedNetworks/seed/issues/1410)) ([c4cbd36](https://github.com/MustardSeedNetworks/seed/commit/c4cbd36fee35b4b9c47baecdcc8901c1f2cbfd52))
* **api:** convert Update routes to registry ([#1411](https://github.com/MustardSeedNetworks/seed/issues/1411)) ([c2d89a7](https://github.com/MustardSeedNetworks/seed/commit/c2d89a77bae589c1ee79b308ffcc4d22a596d188))
* **api:** expose IncludeNameRes + IncludeProfiling on EngineScanRequest (P7 S4.1c) ([#1502](https://github.com/MustardSeedNetworks/seed/issues/1502)) ([dd7cc62](https://github.com/MustardSeedNetworks/seed/commit/dd7cc624af7f9d3c157d26cab12248936501cb81))
* **api:** make HTTP method + body-limit authoritative in the route registry ([#1530](https://github.com/MustardSeedNetworks/seed/issues/1530)) ([8314d24](https://github.com/MustardSeedNetworks/seed/commit/8314d246c114096fc32d16e5ed42d0e139f3c28e))
* **api:** migrate bluetooth/wifi-discovery/device scans to job kinds (ADR-0005) ([#1474](https://github.com/MustardSeedNetworks/seed/issues/1474)) ([f28a890](https://github.com/MustardSeedNetworks/seed/commit/f28a890ac48d3a8ed331a0de2cc3299487cba8db))
* **api:** migrate discovery engine scan to a job kind (ADR-0005) ([#1473](https://github.com/MustardSeedNetworks/seed/issues/1473)) ([857eb64](https://github.com/MustardSeedNetworks/seed/commit/857eb645018e4bed9d68898bdcac9042a44fc83f))
* **api:** migrate iperf3 client test to a job kind (ADR-0005) ([#1471](https://github.com/MustardSeedNetworks/seed/issues/1471)) ([0fc9f2a](https://github.com/MustardSeedNetworks/seed/commit/0fc9f2a2023e6b0dd4ce7542e76556823eb62db0))
* **api:** migrate speedtest to a unified job kind (ADR-0005) ([#1470](https://github.com/MustardSeedNetworks/seed/issues/1470)) ([5a447f3](https://github.com/MustardSeedNetworks/seed/commit/5a447f312408c2737cbda5887f188c53260193e6))
* **api:** migrate vulnerability scan to a job kind (ADR-0005) ([#1472](https://github.com/MustardSeedNetworks/seed/issues/1472)) ([f937e86](https://github.com/MustardSeedNetworks/seed/commit/f937e8608487942e924fd2fc485a85d55662183d))
* **bluetooth:** Bluetooth visibility UI (card + full-screen device modal) ([#1520](https://github.com/MustardSeedNetworks/seed/issues/1520)) ([8177448](https://github.com/MustardSeedNetworks/seed/commit/8177448148bc5b3528da09da1663c5055288fe4b))
* **bluetooth:** decode manufacturer ID, GATT services, and BLE appearance ([#1517](https://github.com/MustardSeedNetworks/seed/issues/1517)) ([67b2168](https://github.com/MustardSeedNetworks/seed/commit/67b21682ee6d0757086d2dbe16be67b9947c7781))
* **config:** separate credential encryption key from JWTSecret (ADR-0015) ([#1549](https://github.com/MustardSeedNetworks/seed/issues/1549)) ([69e19c5](https://github.com/MustardSeedNetworks/seed/commit/69e19c549fbde40559939e2c8b43f58bb781ce18))
* **contract:** code-first contract decision (ADR-0003 amended) + widen DTO coverage ([#1413](https://github.com/MustardSeedNetworks/seed/issues/1413)) ([d8d70ba](https://github.com/MustardSeedNetworks/seed/commit/d8d70ba5785cde926a8c833bc37917497f7aa33e))
* **contract:** widen DTO coverage batch 2 (7 DTOs); flag nested-defs blocker ([#1414](https://github.com/MustardSeedNetworks/seed/issues/1414)) ([35111cb](https://github.com/MustardSeedNetworks/seed/commit/35111cb1678c6eb750c457478ce8c55583924a61))
* **contract:** widen DTO coverage batch 3 (+9 SAP/network/discovery) ([#1416](https://github.com/MustardSeedNetworks/seed/issues/1416)) ([902eb32](https://github.com/MustardSeedNetworks/seed/commit/902eb32b1d2a888054bda65cbea6282d9bcec268))
* **contract:** widen DTO coverage batch 4 (+10 SAP/network settings) ([#1418](https://github.com/MustardSeedNetworks/seed/issues/1418)) ([140beba](https://github.com/MustardSeedNetworks/seed/commit/140beba6e85c50804e9595f2ba040b43637b20be))
* **contract:** widen DTO coverage batch 5 (+22 health-check DTOs) ([#1419](https://github.com/MustardSeedNetworks/seed/issues/1419)) ([b786040](https://github.com/MustardSeedNetworks/seed/commit/b786040e20f2f4e2a1e75e76f591c2cac2e7ebed))
* **contract:** widen DTO coverage batch 6 (+11 iperf/tools/dns/engine) ([#1420](https://github.com/MustardSeedNetworks/seed/issues/1420)) ([40beeda](https://github.com/MustardSeedNetworks/seed/commit/40beeda8271986723fcaa6d9970c746d50a1067e))
* **contract:** widen DTO coverage batch 7 (+16 users/tokens/update/sso/logs) ([#1421](https://github.com/MustardSeedNetworks/seed/issues/1421)) ([b31b585](https://github.com/MustardSeedNetworks/seed/commit/b31b58572ba90c5bff35a5fa6ee5e1cb7f69c62a))
* **contract:** widen DTO coverage batch 8 (+10 survey) — self-contained set complete ([#1422](https://github.com/MustardSeedNetworks/seed/issues/1422)) ([f50d8f6](https://github.com/MustardSeedNetworks/seed/commit/f50d8f6919b6db406c84a0fbf6bac747320639c0))
* **database:** add proven goose schema baseline (ADR-0006, Phase 5b-1) ([#1477](https://github.com/MustardSeedNetworks/seed/issues/1477)) ([f2d41b0](https://github.com/MustardSeedNetworks/seed/commit/f2d41b0aac898f4ef6e3a508efe97f587b9e700f))
* **database:** durable jobs table + repository (ADR-0005, Phase 5c-1) ([#1481](https://github.com/MustardSeedNetworks/seed/issues/1481)) ([86e71b3](https://github.com/MustardSeedNetworks/seed/commit/86e71b3e82699976c1f2ac217e2c07e3b4860f26))
* **database:** swap migration runner to goose (ADR-0006, Phase 5b-2) ([#1478](https://github.com/MustardSeedNetworks/seed/issues/1478)) ([21ee962](https://github.com/MustardSeedNetworks/seed/commit/21ee9625a04f16cb7cfc6cff1c7a2e77cf4d3ea2))
* **discovery:** emit phase-grained scan progress from the engine (P7 S4.2) ([#1501](https://github.com/MustardSeedNetworks/seed/issues/1501)) ([95254e7](https://github.com/MustardSeedNetworks/seed/commit/95254e73711e34e82091343af2084444c027dc12))
* **discovery:** fold port-scan intensity + timing into the engine (P7 S4.1) ([#1500](https://github.com/MustardSeedNetworks/seed/issues/1500)) ([14839df](https://github.com/MustardSeedNetworks/seed/commit/14839df85faa606f94270dfb67c0c2b4c186ad86))
* **jobs:** add durable Store seam to the runner (ADR-0005, Phase 5c-2) ([#1482](https://github.com/MustardSeedNetworks/seed/issues/1482)) ([4b2dfdb](https://github.com/MustardSeedNetworks/seed/commit/4b2dfdb95a2435742e3880096d53771bd24e413f))
* **jobs:** durable Idempotency-Key store for POST /jobs (ADR-0005, Phase 5c-4) ([#1484](https://github.com/MustardSeedNetworks/seed/issues/1484)) ([e55f2db](https://github.com/MustardSeedNetworks/seed/commit/e55f2db8a8b18f9afd08e2cbae65fd9755b53066))
* **jobs:** wire durable SQLite store into the runner + boot recovery (ADR-0005, Phase 5c-3) ([#1483](https://github.com/MustardSeedNetworks/seed/issues/1483)) ([8ca9eb9](https://github.com/MustardSeedNetworks/seed/commit/8ca9eb9de6df5f03bae50c2a5a1ce3f252612894))
* **jobs:** wire jobs retention into the maintenance loop (ADR-0005, Phase 5c) ([#1485](https://github.com/MustardSeedNetworks/seed/issues/1485)) ([a2e0593](https://github.com/MustardSeedNetworks/seed/commit/a2e059368869e5fc439e54d60d985218dc7b03bb))
* **outbox:** transactional outbox relay for durable event delivery (ADR-0017) ([#1562](https://github.com/MustardSeedNetworks/seed/issues/1562)) ([958b6e8](https://github.com/MustardSeedNetworks/seed/commit/958b6e84f55d8cf421a2a34547051ec1fe11845c))
* **path:** unify L2+L3 path discovery into one ordered timeline ([#1436](https://github.com/MustardSeedNetworks/seed/issues/1436)) ([5f070bd](https://github.com/MustardSeedNetworks/seed/commit/5f070bd45e2f48e4c7ef0c7938556cacbbc186e4))
* **platform:** add in-process domain event bus (ADR-0004) ([#1466](https://github.com/MustardSeedNetworks/seed/issues/1466)) ([8831d8f](https://github.com/MustardSeedNetworks/seed/commit/8831d8f12cc769f0f27e74900fd362f77279b7c4))
* **platform:** add unified async job runner core (ADR-0005) ([#1467](https://github.com/MustardSeedNetworks/seed/issues/1467)) ([1194daf](https://github.com/MustardSeedNetworks/seed/commit/1194daffcf823a4d3b743a143fadfd7ff61cce4b))
* **profiles:** optimistic concurrency via ETag / If-Match (Phase 5) ([#1559](https://github.com/MustardSeedNetworks/seed/issues/1559)) ([558e923](https://github.com/MustardSeedNetworks/seed/commit/558e9239d63fbd9da050f398246fe17ae75cd0dc))
* **profiles:** row_version optimistic-concurrency token (Phase 5 hardening) ([#1561](https://github.com/MustardSeedNetworks/seed/issues/1561)) ([4a1c9d7](https://github.com/MustardSeedNetworks/seed/commit/4a1c9d7be9be9132bf5f3b66258676ad3e4c8407))
* **schema:** publish profile envelope schemas (config as opaque JSON) ([#1465](https://github.com/MustardSeedNetworks/seed/issues/1465)) ([2bd1639](https://github.com/MustardSeedNetworks/seed/commit/2bd16394b2d8db7ffb43c9f580d9caf51ec0ac08))
* **schema:** publish self-contained composer DTO schemas ([#1454](https://github.com/MustardSeedNetworks/seed/issues/1454)) ([902ce46](https://github.com/MustardSeedNetworks/seed/commit/902ce46c90ab934881f2b3f7c358d30604258916))
* **schema:** register config.Config as the code-first Config type (P7 S6.1) ([#1510](https://github.com/MustardSeedNetworks/seed/issues/1510)) ([d9b6008](https://github.com/MustardSeedNetworks/seed/commit/d9b600810c80bdffbc9276d7025cff900f5a4248))
* **schema:** register EngineDiscoveryResponse via the ADR-0008 pure-data exception (P7 S2) ([#1499](https://github.com/MustardSeedNetworks/seed/issues/1499)) ([c8599af](https://github.com/MustardSeedNetworks/seed/commit/c8599af9799014023a63fc8f989bfc7415abc563))
* **schema:** register JobResponse + CreateJobRequest DTOs (P7 S1a) ([#1497](https://github.com/MustardSeedNetworks/seed/issues/1497)) ([49ee599](https://github.com/MustardSeedNetworks/seed/commit/49ee599b674379e08158faa95b9e801f736e153e))
* **settings:** optimistic concurrency via ETag / If-Match (Phase 5) ([#1560](https://github.com/MustardSeedNetworks/seed/issues/1560)) ([e15bfb9](https://github.com/MustardSeedNetworks/seed/commit/e15bfb906a74f7d8958f684f4f3909011263918f))
* **ui:** add jobs client + job event stream hook (P7 S1b) ([#1498](https://github.com/MustardSeedNetworks/seed/issues/1498)) ([9937a20](https://github.com/MustardSeedNetworks/seed/commit/9937a2037e9e9e48d5b83f496616d450179b2668))
* **ui:** add useEnginePhase hook tracking the current scan phase (P7 S3.2a) ([#1504](https://github.com/MustardSeedNetworks/seed/issues/1504)) ([79aca7e](https://github.com/MustardSeedNetworks/seed/commit/79aca7e49f157b93bb39933a43836f3396d7f653))
* **ui:** add useEngineScan hook driving discovery via the jobs spine (P7 S3.1) ([#1503](https://github.com/MustardSeedNetworks/seed/issues/1503)) ([83ea33a](https://github.com/MustardSeedNetworks/seed/commit/83ea33a5a8d4c221bb0b57c1343ef29fa183cdb3))
* **ui:** migrate discovery card onto the engine-scan job (P7 S3.2b) ([#1505](https://github.com/MustardSeedNetworks/seed/issues/1505)) ([cbd634b](https://github.com/MustardSeedNetworks/seed/commit/cbd634b631200d8869dd4b837f68cb66a0258e93))
* **wifi:** 802.11 decoder + airspace model foundation (W1+W2) ([#1526](https://github.com/MustardSeedNetworks/seed/issues/1526)) ([6245b89](https://github.com/MustardSeedNetworks/seed/commit/6245b89de14d3aea7b48cd175fb76be1be3ced0c))
* **wifi:** add deauth/disassoc-flood anomaly rule (w4e) ([#1544](https://github.com/MustardSeedNetworks/seed/issues/1544)) ([ff4ee00](https://github.com/MustardSeedNetworks/seed/commit/ff4ee0028cedfe3ce2f90f2583e787650682fe6e))
* **wifi:** add rogue-ap-on-lan cross-reference rule (w7) ([#1545](https://github.com/MustardSeedNetworks/seed/issues/1545)) ([acf6814](https://github.com/MustardSeedNetworks/seed/commit/acf68142d4c060d20c8d7764188a7d7d2770b28f))
* **wifi:** airspace tree + anomaly stream UI (W6) ([#1539](https://github.com/MustardSeedNetworks/seed/issues/1539)) ([5535585](https://github.com/MustardSeedNetworks/seed/commit/5535585104111e880772782a5dcc03385416561d))
* **wifi:** airspace visibility service (W5a) ([#1533](https://github.com/MustardSeedNetworks/seed/issues/1533)) ([691f644](https://github.com/MustardSeedNetworks/seed/commit/691f6446667c8c949253db102aa8e524421c11a8))
* **wifi:** anomaly catalog + airspace rules (W4b) ([#1532](https://github.com/MustardSeedNetworks/seed/issues/1532)) ([66e0a0f](https://github.com/MustardSeedNetworks/seed/commit/66e0a0fb365bfb88043c6941c405e23f3fe5be6d))
* **wifi:** bss-load + channel-width anomaly rules (W4d) ([#1540](https://github.com/MustardSeedNetworks/seed/issues/1540)) ([2b8d729](https://github.com/MustardSeedNetworks/seed/commit/2b8d72982ffe1b47a648c7d43f792e367e0cf910))
* **wifi:** four buildable-now anomaly rules (W4c) ([#1535](https://github.com/MustardSeedNetworks/seed/issues/1535)) ([988147f](https://github.com/MustardSeedNetworks/seed/commit/988147f4a44b00b06e96ce3fe91347d3af658e0f))
* **wifi:** monitor-mode auto-enablement (W3 follow-up) ([#1538](https://github.com/MustardSeedNetworks/seed/issues/1538)) ([996bc66](https://github.com/MustardSeedNetworks/seed/commit/996bc66806a226aed6417ea8e688eb5555a2bbd6))
* **wifi:** monitor-mode capture producer (W3) ([#1536](https://github.com/MustardSeedNetworks/seed/issues/1536)) ([25f6ea7](https://github.com/MustardSeedNetworks/seed/commit/25f6ea763d316feac4e3c41590de773bf0f4071d))
* **wifi:** pro-gated airspace + anomaly read API (W5b) ([#1534](https://github.com/MustardSeedNetworks/seed/issues/1534)) ([05a5bbf](https://github.com/MustardSeedNetworks/seed/commit/05a5bbfdb787cb055935ebcf4c91f2714e97dbf3))
* **wifi:** regulatory-violation rule (802.11d, 2.4 GHz) ([#1537](https://github.com/MustardSeedNetworks/seed/issues/1537)) ([336a0fa](https://github.com/MustardSeedNetworks/seed/commit/336a0fa3a73f617e6824fa8d8dc1586ddae3f004))
* **wifi:** run the anomaly engine over wi-fi survey samples ([#1543](https://github.com/MustardSeedNetworks/seed/issues/1543)) ([dcee9c8](https://github.com/MustardSeedNetworks/seed/commit/dcee9c821470377c605cd46752c3f2b97fc78851))


### Bug Fixes

* **config:** unify on-disk config format to JSON (seed.json) ([#1528](https://github.com/MustardSeedNetworks/seed/issues/1528)) ([3663f25](https://github.com/MustardSeedNetworks/seed/commit/3663f25090d7801d568bcf8c6e18787902c7dc2f))
* **contract:** gen-types handles nested-type DTOs (unblocks bulk rollout) ([#1415](https://github.com/MustardSeedNetworks/seed/issues/1415)) ([323e0fd](https://github.com/MustardSeedNetworks/seed/commit/323e0fd3f34f4b1697f85079bc9ab78b68cd8e18))
* **database:** enforce owner-only (0600) permissions on the database file ([#1546](https://github.com/MustardSeedNetworks/seed/issues/1546)) ([1f4c989](https://github.com/MustardSeedNetworks/seed/commit/1f4c9892511978ff0a87196fc02e5480ce78e1b6))
* **deploy:** do not auto-open the firewall on install; require opt-in ([#1529](https://github.com/MustardSeedNetworks/seed/issues/1529)) ([437cb00](https://github.com/MustardSeedNetworks/seed/commit/437cb0066ce1e69992e9e786975deddc0a7c1d4e))
* **e2e:** de-flake gateway IPv6/IPv4 test on WebKit ([#1518](https://github.com/MustardSeedNetworks/seed/issues/1518)) ([2a4029e](https://github.com/MustardSeedNetworks/seed/commit/2a4029e682897096dc26aa77deab74bcde856bb0))
* **help:** add HelpDrawer sections for alerts, polling-targets, topology ([#1425](https://github.com/MustardSeedNetworks/seed/issues/1425)) ([758f485](https://github.com/MustardSeedNetworks/seed/commit/758f4857de6d36db7fd3af5b6e5fc7c6aa4d74af))
* **license:** memoize device fingerprint to stop spurious invalidation ([#1523](https://github.com/MustardSeedNetworks/seed/issues/1523)) ([50aabc8](https://github.com/MustardSeedNetworks/seed/commit/50aabc896da33b9603cc13f9e2fb2533fe767981))
* **ui:** bring AlertsPage onto semantic design tokens (P7 S0) ([#1492](https://github.com/MustardSeedNetworks/seed/issues/1492)) ([5826432](https://github.com/MustardSeedNetworks/seed/commit/5826432c45cd61557657fded5e8e87889ba08b19))
* **ui:** bring PollingTargetsPage onto semantic design tokens (P7 S0) ([#1493](https://github.com/MustardSeedNetworks/seed/issues/1493)) ([a295e3e](https://github.com/MustardSeedNetworks/seed/commit/a295e3e8f17ab3d76bf898a4352200e3d1ec3475))
* **ui:** bring TopologyPage onto semantic design tokens (P7 S0) ([#1491](https://github.com/MustardSeedNetworks/seed/issues/1491)) ([36e61e5](https://github.com/MustardSeedNetworks/seed/commit/36e61e5b6a801d545627e7d2bc57dc38ea482227))
* **ui:** rename customer-facing 'Wi-Fi Planning Mode' to 'Wi-Fi Survey Mode' (l3) ([#1569](https://github.com/MustardSeedNetworks/seed/issues/1569)) ([bad996e](https://github.com/MustardSeedNetworks/seed/commit/bad996e1e45aa13004fa3d2f64de55db09eae992))
* **ui:** stop the FAB presenting a partial run as complete (c2) ([#1568](https://github.com/MustardSeedNetworks/seed/issues/1568)) ([07cecb7](https://github.com/MustardSeedNetworks/seed/commit/07cecb7411a16a3596139ba8935ba8f801a480f1))
* **ui:** surface NMS pages in the sidebar + guard nav/route parity (h3) ([#1565](https://github.com/MustardSeedNetworks/seed/issues/1565)) ([c02d9a2](https://github.com/MustardSeedNetworks/seed/commit/c02d9a2637a3c3276d9bc1947a36a8427192b960))
* **ui:** unblock frontend gate (@storybook/react devDep) + repair reports-page e2e ([#1566](https://github.com/MustardSeedNetworks/seed/issues/1566)) ([9dfe217](https://github.com/MustardSeedNetworks/seed/commit/9dfe21748e5e24f8385137d1442fcad5b310f772))

## [0.208.0](https://github.com/krisarmstrong/seed/compare/v0.207.0...v0.208.0) (2026-06-01)


### Features

* **alerts:** load listener rules from db with hot reload ([#1386](https://github.com/krisarmstrong/seed/issues/1386)) ([2b0082c](https://github.com/krisarmstrong/seed/commit/2b0082c4691e324f6ea71a33a8490d8d947c6e3a))
* **alerts:** replay observation state on startup ([#1399](https://github.com/krisarmstrong/seed/issues/1399)) ([06600ee](https://github.com/krisarmstrong/seed/commit/06600eec96ce89966942c815666b7e19ff1e2431))
* **alerts:** time-windowed rule thresholds ([#1398](https://github.com/krisarmstrong/seed/issues/1398)) ([ee2a991](https://github.com/krisarmstrong/seed/commit/ee2a991abe77bcb0ef901c72ccfcbb4e57ec1031))
* **api:** /api/v1/engines admin endpoint (stage a5.8, item 3) ([#1364](https://github.com/krisarmstrong/seed/issues/1364)) ([ef4fa05](https://github.com/krisarmstrong/seed/commit/ef4fa05f9f191db98659fbede66c225bf03db0a8))
* **api:** alert-rule editor (stage a5.10, item 5) ([#1366](https://github.com/krisarmstrong/seed/issues/1366)) ([871414c](https://github.com/krisarmstrong/seed/commit/871414c866de7c626ec906c1af2922bf9b3a8722))
* **api:** list arp bindings via /topology/arp ([#1387](https://github.com/krisarmstrong/seed/issues/1387)) ([9840f66](https://github.com/krisarmstrong/seed/commit/9840f66448cc33fff56e4a95b5dd1e157b3398eb)), closes [#1382](https://github.com/krisarmstrong/seed/issues/1382) [#1367](https://github.com/krisarmstrong/seed/issues/1367)
* **api:** per-tier engine gating (stage a5.9, item 4) ([#1365](https://github.com/krisarmstrong/seed/issues/1365)) ([8f628dc](https://github.com/krisarmstrong/seed/commit/8f628dce708278cd7d0f72a8cb7b73e42c9994cf))
* **engine:** optional reporter interface + /engines status surface ([#1389](https://github.com/krisarmstrong/seed/issues/1389)) ([19c117e](https://github.com/krisarmstrong/seed/commit/19c117e6f5cd4fda799f8a43ba1a86735cb53705))
* **ui:** alert-rules editor page ([#1397](https://github.com/krisarmstrong/seed/issues/1397)) ([af4f85c](https://github.com/krisarmstrong/seed/commit/af4f85c610e0e721ebdcc5e1d87be6499b6552f3))
* **ui:** alerts page — list + ack + resolve (stage a5.7) ([#1363](https://github.com/krisarmstrong/seed/issues/1363)) ([6e2d3e7](https://github.com/krisarmstrong/seed/commit/6e2d3e70774d9ab874b5eade3d4c9663ca8ec448))
* **ui:** polling targets crud page (stage a5.5) ([#1361](https://github.com/krisarmstrong/seed/issues/1361)) ([c3734af](https://github.com/krisarmstrong/seed/commit/c3734af7cd8aa1228707f04ca8f42c92dbb90eb0))
* **ui:** topology page — nodes list + node detail (stage a5.6) ([#1362](https://github.com/krisarmstrong/seed/issues/1362)) ([55de802](https://github.com/krisarmstrong/seed/commit/55de80281393a59a1defd4e2077f8eb2d4a36904))


### Bug Fixes

* **test:** serialize snmptrap tests to avoid upstream gosnmp race ([#1388](https://github.com/krisarmstrong/seed/issues/1388)) ([6280df4](https://github.com/krisarmstrong/seed/commit/6280df4ca4d8fde3a33043b839e8f722da0d1ab5))

## [0.207.0](https://github.com/krisarmstrong/seed/compare/v0.206.0...v0.207.0) (2026-05-31)


### Features

* **api:** server lifecycle via engine.registry (stage a3.5d) ([#1345](https://github.com/krisarmstrong/seed/issues/1345)) ([8930e5b](https://github.com/krisarmstrong/seed/commit/8930e5b32b6a7443a5a22098ae006effeac75fed))
* **engine:** minimal engine interface + lifecycle registry (stage a3.5a) ([#1343](https://github.com/krisarmstrong/seed/issues/1343)) ([7230f08](https://github.com/krisarmstrong/seed/commit/7230f08080f57d9a6f0ffe437fa71a01b3da5005))
* **listener:** syslog udp listener + listener_events persistence (stage a3.5e-1) ([#1347](https://github.com/krisarmstrong/seed/issues/1347)) ([a80136d](https://github.com/krisarmstrong/seed/commit/a80136db157a9a3f1120b5a1ddfe5ab932d48f91))
* **retention:** unified tier-aware retention engine (Stage A2) ([#1330](https://github.com/krisarmstrong/seed/issues/1330)) ([20fd168](https://github.com/krisarmstrong/seed/commit/20fd168d7267b629b01adb3b7b1af70a06b68491))
* **snmp:** arp collector (stage a3.5) ([#1338](https://github.com/krisarmstrong/seed/issues/1338)) ([03efa76](https://github.com/krisarmstrong/seed/commit/03efa76199c75f89a72735ef54681b6438c6ade8))
* **snmp:** bgp4_mib peer collector (stage a3.9) ([#1342](https://github.com/krisarmstrong/seed/issues/1342)) ([1af3269](https://github.com/krisarmstrong/seed/commit/1af32694490987e4a5af860a130b26617820aa94))
* **snmp:** cdp neighbor collector (stage a3.4b) ([#1336](https://github.com/krisarmstrong/seed/issues/1336)) ([2ca9a89](https://github.com/krisarmstrong/seed/commit/2ca9a89b61654f30c112801c73e9e6167c80aa4d))
* **snmp:** collector-chain poller scaffold (stage a3.1) ([#1332](https://github.com/krisarmstrong/seed/issues/1332)) ([e740ae0](https://github.com/krisarmstrong/seed/commit/e740ae018061ff2021ce5b7c3ebbb01ba1ffa41e))
* **snmp:** fdb collector (stage a3.6) ([#1339](https://github.com/krisarmstrong/seed/issues/1339)) ([b5092e5](https://github.com/krisarmstrong/seed/commit/b5092e53bfe72f91079873016fd367f281aeb71d))
* **snmp:** fdp neighbor collector via cdp wrapper (stage a3.4c) ([#1337](https://github.com/krisarmstrong/seed/issues/1337)) ([cfcd0d4](https://github.com/krisarmstrong/seed/commit/cfcd0d4943410d8c85e540da35759c412a9d7b7e))
* **snmp:** gosnmp-backed client factory (stage a3.5c) ([#1346](https://github.com/krisarmstrong/seed/issues/1346)) ([970bd2c](https://github.com/krisarmstrong/seed/commit/970bd2c18d05360624558e05b359e1d2448194dc))
* **snmp:** host_resources collector (stage a3.8) ([#1341](https://github.com/krisarmstrong/seed/issues/1341)) ([7ae707f](https://github.com/krisarmstrong/seed/commit/7ae707fc45285ce8d699ee6ac0c191dd4b04adad))
* **snmp:** if_table collector (stage a3.3) ([#1334](https://github.com/krisarmstrong/seed/issues/1334)) ([d361c53](https://github.com/krisarmstrong/seed/commit/d361c53060ce42e11595b9faa7bc4f7155f37e3d))
* **snmp:** lldp neighbor collector (stage a3.4) ([#1335](https://github.com/krisarmstrong/seed/issues/1335)) ([8ed4f01](https://github.com/krisarmstrong/seed/commit/8ed4f0193452d6fc864b1ddefb615a981016c04e))
* **snmp:** orchestrator + observation persistence (stage a3.5b) ([#1344](https://github.com/krisarmstrong/seed/issues/1344)) ([a6c7cf1](https://github.com/krisarmstrong/seed/commit/a6c7cf1854279428a24321b977aaacc0584cdd15))
* **snmp:** routing collector (stage a3.7) ([#1340](https://github.com/krisarmstrong/seed/issues/1340)) ([129e105](https://github.com/krisarmstrong/seed/commit/129e105a4b9a3d7c98da8db700997d206bb2b201))
* **snmp:** sys_info collector (stage a3.2) ([#1333](https://github.com/krisarmstrong/seed/issues/1333)) ([7acf498](https://github.com/krisarmstrong/seed/commit/7acf4988f27e72fe46d0ed3dac26fbd4fc8a93db))

## [0.206.0](https://github.com/krisarmstrong/seed/compare/v0.205.0...v0.206.0) (2026-05-31)


### Features

* **api:** wire probe engine into server lifecycle (Stage A1.8) ([#1326](https://github.com/krisarmstrong/seed/issues/1326)) ([cbdacac](https://github.com/krisarmstrong/seed/commit/cbdacacc3fd7fb52a48543980b53226e0484fd3d))
* **db:** drop superseded dns_monitors / ssl_monitors / cert_observations (Stage A1.9) ([#1327](https://github.com/krisarmstrong/seed/issues/1327)) ([0fd3e11](https://github.com/krisarmstrong/seed/commit/0fd3e11c6249be7bf428d84e5b4cdaa08fd0c9f4))
* **probe:** engine lifecycle - storage + scheduler + RunNow (Stage A1.3b) ([#1325](https://github.com/krisarmstrong/seed/issues/1325)) ([0ed1138](https://github.com/krisarmstrong/seed/commit/0ed113883b274fbb00e467a794086123c06929a6))
* **probe:** ping checker via TCP fallback (Stage A1.7 - 1 of N) ([#1328](https://github.com/krisarmstrong/seed/issues/1328)) ([93590dc](https://github.com/krisarmstrong/seed/commit/93590dc1be42295aa6fa6f30e4fa94781eb1c382))
* V1.0 unified architecture foundation (Stage A0 + A1.1-A1.5) ([#1323](https://github.com/krisarmstrong/seed/issues/1323)) ([6004b02](https://github.com/krisarmstrong/seed/commit/6004b02d3e1ae4e8237014206151259c5de83ea0))


### Bug Fixes

* **e2e:** drop .or() in 401 test - strict-mode violation when both render ([#1322](https://github.com/krisarmstrong/seed/issues/1322)) ([d00719b](https://github.com/krisarmstrong/seed/commit/d00719b357740e719e3643ed679426d0b571d44e))
* **e2e:** drop top-level theme-toggle smoke test from seed ([#1297](https://github.com/krisarmstrong/seed/issues/1297)) ([f4d44ea](https://github.com/krisarmstrong/seed/commit/f4d44ea25b55571f06e33d758cab00279a0f4b14))
* **e2e:** mock /api/v1/sap/gateway + add NetworkPage help + race-free FAB keyboard test ([#1321](https://github.com/krisarmstrong/seed/issues/1321)) ([3443d99](https://github.com/krisarmstrong/seed/commit/3443d9974481f6309ddd1f92f91a263e188692f2))
* **e2e:** override storageState for 4 login-form error-scenarios ([#1316](https://github.com/krisarmstrong/seed/issues/1316)) ([26451bb](https://github.com/krisarmstrong/seed/commit/26451bbed33f5121d6dc2311cfb4948f35bf5373))
* **e2e:** route gateway + dashboard card tests to the right pages ([#1315](https://github.com/krisarmstrong/seed/issues/1315)) ([0484ce2](https://github.com/krisarmstrong/seed/commit/0484ce2655684ae6e88cf612fee81b0b58bfebaf))
* **ui:** logout synchronously clears legacy localStorage keys ([#1317](https://github.com/krisarmstrong/seed/issues/1317)) ([7233b8c](https://github.com/krisarmstrong/seed/commit/7233b8c5d6ba2a6aec1a0c601f6affc19f835291))

## [0.205.0](https://github.com/krisarmstrong/seed/compare/v0.204.0...v0.205.0) (2026-05-30)


### Features

* **api:** gate /events SSE on live_telemetry — close Pro revenue leak ([#1278](https://github.com/krisarmstrong/seed/issues/1278)) ([f08b8ef](https://github.com/krisarmstrong/seed/commit/f08b8ef17b999c88af341ccd5d382d1d1f5a09aa))
* **api:** gate wifi_roam_analysis on survey response — close revenue leak ([#1280](https://github.com/krisarmstrong/seed/issues/1280)) ([bdec2ff](https://github.com/krisarmstrong/seed/commit/bdec2ff922725d83ca737e97a876415a87ebe016))

## [0.204.0](https://github.com/krisarmstrong/seed/compare/v0.203.0...v0.204.0) (2026-05-29)


### Features

* **a11y:** axe-core test harness + DiscoveryModal clear-button label ([#1272](https://github.com/krisarmstrong/seed/issues/1272)) ([8d8913d](https://github.com/krisarmstrong/seed/commit/8d8913d46f15c37f0964c030f33cadc84007bb8d))
* **cli:** example blocks on all commands + help completeness test ([#1273](https://github.com/krisarmstrong/seed/issues/1273)) ([8cadbb1](https://github.com/krisarmstrong/seed/commit/8cadbb109307a2e41755efa591695b8e9285472e))
* **help:** add path/reports/logs sections + route-coverage test ([#1274](https://github.com/krisarmstrong/seed/issues/1274)) ([5fc112f](https://github.com/krisarmstrong/seed/commit/5fc112fb779f503039032bf3e4835b18e4a7605c))
* **i18n:** en/es key parity + DNT compliance test ([#1276](https://github.com/krisarmstrong/seed/issues/1276)) ([7c0dc9f](https://github.com/krisarmstrong/seed/commit/7c0dc9f6fc54a81bded5c26745138099680382bb))

## [0.203.0](https://github.com/krisarmstrong/seed/compare/v0.202.1...v0.203.0) (2026-05-29)


### Features

* **api:** enforce viewer read-only via writeGated route wrapper ([#1226](https://github.com/krisarmstrong/seed/issues/1226)) ([#1265](https://github.com/krisarmstrong/seed/issues/1265)) ([b99dae0](https://github.com/krisarmstrong/seed/commit/b99dae0409e68379185b3a9fddd16d49c661c041))
* **api:** per-token role scope for personal-access tokens ([#1255](https://github.com/krisarmstrong/seed/issues/1255)) ([#1268](https://github.com/krisarmstrong/seed/issues/1268)) ([a5078dd](https://github.com/krisarmstrong/seed/commit/a5078dd8ec126d3163225fe8f08becd231be72e4))
* **api:** structured audit log for authz denials ([#1257](https://github.com/krisarmstrong/seed/issues/1257)) ([#1271](https://github.com/krisarmstrong/seed/issues/1271)) ([47bdac6](https://github.com/krisarmstrong/seed/commit/47bdac6ff46e188ee60c748b682a5a26d379a737))
* **config:** refuse CORS `*` origin at startup ([#1256](https://github.com/krisarmstrong/seed/issues/1256)) ([#1269](https://github.com/krisarmstrong/seed/issues/1269)) ([32cd690](https://github.com/krisarmstrong/seed/commit/32cd690973cb4009f8e7bfbf22b554846d27b6df))
* **ui:** role-based write gating with RoleContext + WriteGate ([#1254](https://github.com/krisarmstrong/seed/issues/1254)) ([#1267](https://github.com/krisarmstrong/seed/issues/1267)) ([04a4b35](https://github.com/krisarmstrong/seed/commit/04a4b35c311710d5008627181f541c940701c933))
* **ui:** wrap SettingsDrawer in ReadOnlyView for viewer role ([#1254](https://github.com/krisarmstrong/seed/issues/1254) follow-up) ([#1270](https://github.com/krisarmstrong/seed/issues/1270)) ([2aa3b6d](https://github.com/krisarmstrong/seed/commit/2aa3b6d97d304e544bf745fabbdc371d78f24eb0))

## [0.202.1](https://github.com/krisarmstrong/seed/compare/v0.202.0...v0.202.1) (2026-05-29)


### Bug Fixes

* **ui:** replace undefined bg-surface-secondary token in SLA card ([#1253](https://github.com/krisarmstrong/seed/issues/1253)) ([5d4a922](https://github.com/krisarmstrong/seed/commit/5d4a9228c80546501eadcd678869721a99fd524d))

## [0.202.0](https://github.com/krisarmstrong/seed/compare/v0.201.2...v0.202.0) (2026-05-29)


### Features

* **ui:** establish semantic design-token foundation ([#1246](https://github.com/krisarmstrong/seed/issues/1246)) ([49013de](https://github.com/krisarmstrong/seed/commit/49013de44b56ee8bd161035b6d21edca5aef6e89))


### Bug Fixes

* **ui:** fix stale brand green in canvas/PDF; wire canvas markers to tokens ([#1249](https://github.com/krisarmstrong/seed/issues/1249)) ([055c923](https://github.com/krisarmstrong/seed/commit/055c9237d0d9aa7901672852defca1ce1c4a589d))
* **ui:** repair token-discipline guard and close remaining color leaks ([#1251](https://github.com/krisarmstrong/seed/issues/1251)) ([6dd96c0](https://github.com/krisarmstrong/seed/commit/6dd96c0c55a7f1c02cb460a6d9db08bca4cc6c7b))

## [0.201.2](https://github.com/krisarmstrong/seed/compare/v0.201.1...v0.201.2) (2026-05-29)


### Bug Fixes

* **security:** rate-limit /auth/refresh ([#1224](https://github.com/krisarmstrong/seed/issues/1224)) ([#1243](https://github.com/krisarmstrong/seed/issues/1243)) ([641b79d](https://github.com/krisarmstrong/seed/commit/641b79dd4e9f73a956cd01033c5c62414ae156ed))

## [0.201.1](https://github.com/krisarmstrong/seed/compare/v0.201.0...v0.201.1) (2026-05-28)


### Bug Fixes

* **ui:** replace broken help modal with data-driven help drawer ([#43](https://github.com/krisarmstrong/seed/issues/43)) ([#1239](https://github.com/krisarmstrong/seed/issues/1239)) ([11384f3](https://github.com/krisarmstrong/seed/commit/11384f3ad2aa3a3bf73065d5648e45300bb0686e))
* **ui:** settings drawer focus trap — drop stopPropagation that defeated it ([#1240](https://github.com/krisarmstrong/seed/issues/1240)) ([41c2cbd](https://github.com/krisarmstrong/seed/commit/41c2cbd6498cb98118af85537d20fa18c2e10e0c))

## [0.201.0](https://github.com/krisarmstrong/seed/compare/v0.200.0...v0.201.0) (2026-05-28)


### Features

* **ui:** converge settings drawer shell — focus trap + slide-in (Phase 3c) ([#1236](https://github.com/krisarmstrong/seed/issues/1236)) ([50da4e0](https://github.com/krisarmstrong/seed/commit/50da4e0ae736920786b4193a755161f5d115f131))
* **ui:** converge Tooltip to the shared text/side design (Phase 3a) ([#1235](https://github.com/krisarmstrong/seed/issues/1235)) ([f04b9c4](https://github.com/krisarmstrong/seed/commit/f04b9c4cfe1610559e60806623b7db980691bf39))


### Bug Fixes

* **ui:** re-sync shell from stem — sidebar shows the product name ([#1233](https://github.com/krisarmstrong/seed/issues/1233)) ([2a4641b](https://github.com/krisarmstrong/seed/commit/2a4641b367ccf17e38c57d8e67ed28f01dca054f))

## [0.200.0](https://github.com/krisarmstrong/seed/compare/v0.199.0...v0.200.0) (2026-05-28)


### Features

* **interfaces:** settings ui for multi_interface ([#1210](https://github.com/krisarmstrong/seed/issues/1210)) ([4e6de69](https://github.com/krisarmstrong/seed/commit/4e6de694eb96dbfcf514346af74db12cb86c445d))
* **netif:** linkmonitor pool for multi_interface fan-out ([#1219](https://github.com/krisarmstrong/seed/issues/1219)) ([b2df3fb](https://github.com/krisarmstrong/seed/commit/b2df3fb53dfa74098a5ac936d70e45db07fe8252))
* **seed#1191:** multi_user CRUD + schema hardening + SSO columns ([#1204](https://github.com/krisarmstrong/seed/issues/1204)) ([5c3c6b9](https://github.com/krisarmstrong/seed/commit/5c3c6b9f23060b2e1b29d9f0684ffedc98aa1e37))
* **sso:** gate settings PUT and sync IdP users on callback ([#1207](https://github.com/krisarmstrong/seed/issues/1207)) ([2427d4c](https://github.com/krisarmstrong/seed/commit/2427d4c27faf7d67e0a63ffd3d6ed2f744e19190))
* **ui:** sync canonical shell from stem (Phase 1) ([#1222](https://github.com/krisarmstrong/seed/issues/1222)) ([271f5f4](https://github.com/krisarmstrong/seed/commit/271f5f4068a77f99998575f5d727bfbf45a47f44))
* **users:** settings ui for multi_user crud ([#1208](https://github.com/krisarmstrong/seed/issues/1208)) ([2e3af3d](https://github.com/krisarmstrong/seed/commit/2e3af3d464aae6d26fec0ddfd9eb4d675658c701))


### Bug Fixes

* **e2e:** repoint seed specs to sidebar Settings/Help after Phase 2 ([#1231](https://github.com/krisarmstrong/seed/issues/1231)) ([1c4299d](https://github.com/krisarmstrong/seed/commit/1c4299d8c75353c584f282df9b027309bbe4d2de))
* **help-modal:** add esc handler + testid; fix e2e selectors ([#1228](https://github.com/krisarmstrong/seed/issues/1228)) ([e1a74a5](https://github.com/krisarmstrong/seed/commit/e1a74a536206bee7ec5ad3d929fd84387aeeaa26))
* **ui:** re-sync shell from stem to pull page-header-title testid ([#1230](https://github.com/krisarmstrong/seed/issues/1230)) ([7092857](https://github.com/krisarmstrong/seed/commit/7092857d3c7f20eec93300628d7bf847fe91af3e))
* **ui:** users settings TS error blocking CI strict tsc check ([#1229](https://github.com/krisarmstrong/seed/issues/1229)) ([a0b5ced](https://github.com/krisarmstrong/seed/commit/a0b5ced1aa69fef87e33c411783b140ca2a59d37))

## [0.199.0](https://github.com/krisarmstrong/seed/compare/v0.198.0...v0.199.0) (2026-05-27)


### Features

* **i18n:** add useLocale hook + migrate VulnerabilitySettings plural ([#1200](https://github.com/krisarmstrong/seed/issues/1200)) ([f8ad517](https://github.com/krisarmstrong/seed/commit/f8ad517ab43c6ce7c6bd582dc3cb735ec6f65eeb))
* **i18n:** port shared validator + check-keys + add phase 6 i18n tests ([#1203](https://github.com/krisarmstrong/seed/issues/1203)) ([46379ff](https://github.com/krisarmstrong/seed/commit/46379ffa7d55021d5b4eabec04557e75cd3e59fe))
* **license:** mirror keygen v2.2.0 — add sso + drop legacy multi_site/starter multi_interface ([#1197](https://github.com/krisarmstrong/seed/issues/1197)) ([726668e](https://github.com/krisarmstrong/seed/commit/726668e19ef0bb6b3ba74ad7b7a32b1f68077ee0))
* **seed#1192:** multi_interface gate + Ethernet[] / WiFiList[] config ([#1206](https://github.com/krisarmstrong/seed/issues/1206)) ([59fd51d](https://github.com/krisarmstrong/seed/commit/59fd51d6b775c2c74b7c38b34ad41ac9f6b9ff73))
* **seed#1196:** wire multi_client gate on profile-create paths ([#1205](https://github.com/krisarmstrong/seed/issues/1205)) ([2a1b2e7](https://github.com/krisarmstrong/seed/commit/2a1b2e7ae1ab56fa48103abde0406731379e24aa))


### Bug Fixes

* **e2e:** add header-logout testid + retire SVG class fallback in auth-complete ([#1177](https://github.com/krisarmstrong/seed/issues/1177)) ([1a6c9ef](https://github.com/krisarmstrong/seed/commit/1a6c9ef729dd5e3ecfeb44b0cffc9ed1b3fb2701))
* **e2e:** isolate responsive logout tests so they don't poison shared storageState ([#1176](https://github.com/krisarmstrong/seed/issues/1176)) ([935f318](https://github.com/krisarmstrong/seed/commit/935f318a96add5823e80e275088412d9e4a2c51d))
* **e2e:** remove garbage JS in theme-and-help.spec.ts (closes [#1169](https://github.com/krisarmstrong/seed/issues/1169)) ([#1171](https://github.com/krisarmstrong/seed/issues/1171)) ([7cd0d74](https://github.com/krisarmstrong/seed/commit/7cd0d74ca7910fe3e078583cb0b7eead63fe3ee3))
* **e2e:** replace brittle text regexes with stable id selectors (Category B) ([#1174](https://github.com/krisarmstrong/seed/issues/1174)) ([879ee93](https://github.com/krisarmstrong/seed/commit/879ee93fd7fef910620307b9d2526a37e533dc48))
* **e2e:** replace per-page H1 heading regexes with getByTestId (Category C) ([#1173](https://github.com/krisarmstrong/seed/issues/1173)) ([484f6a4](https://github.com/krisarmstrong/seed/commit/484f6a49c6d786d2099aa50afc2ee847e23647ad))
* **e2e:** replace remaining settings-drawer text regexes with testid ([#1179](https://github.com/krisarmstrong/seed/issues/1179)) ([bb36015](https://github.com/krisarmstrong/seed/commit/bb36015816d9e410609b1fb12f2999b7a46ff5ff))
* **e2e:** rewrite global-setup to run login in a single chromium context ([#1172](https://github.com/krisarmstrong/seed/issues/1172)) ([385220c](https://github.com/krisarmstrong/seed/commit/385220cc6bd90f0619f1624fb1d43dd93b1773d6))
* **e2e:** rewrite system-theme test with colorScheme emulation (real assertion) ([#1189](https://github.com/krisarmstrong/seed/issues/1189)) ([6dc2c80](https://github.com/krisarmstrong/seed/commit/6dc2c80c67330db25d820142e7b6f39e0fd1515d))
* **e2e:** sync FAB tests on data-running attribute, not animate-spin (Category D) ([#1175](https://github.com/krisarmstrong/seed/issues/1175)) ([e939137](https://github.com/krisarmstrong/seed/commit/e9391370833c5267dddc8e6b3bf3a3991818bb43))
* **e2e:** use #profile-modal-title id for profile-management modal assertion ([#1178](https://github.com/krisarmstrong/seed/issues/1178)) ([e7fec8d](https://github.com/krisarmstrong/seed/commit/e7fec8d734cd3a3ccc7247f4b050928af28889be))
* **i18n:** replace banned 'open source' with 'source-available' per CLAUDE.md ([#1184](https://github.com/krisarmstrong/seed/issues/1184)) ([ac207b3](https://github.com/krisarmstrong/seed/commit/ac207b3ced7c666f7c4293256505e70dbe0868f8))
* **i18n:** resolve 329 t() calls referencing missing EN locale keys ([#1211](https://github.com/krisarmstrong/seed/issues/1211)) ([3502972](https://github.com/krisarmstrong/seed/commit/3502972c501803da7adee56a74833abb9279d279))
* **i18n:** update document.lang on locale change for a11y ([#1186](https://github.com/krisarmstrong/seed/issues/1186)) ([c357405](https://github.com/krisarmstrong/seed/commit/c3574055da426d1b55244c23c69a59385614daa8))

## [0.198.0](https://github.com/krisarmstrong/seed/compare/v0.197.1...v0.198.0) (2026-05-26)


### Features

* **i18n:** add errors.license.* keys for tier-gating UI ([#1160](https://github.com/krisarmstrong/seed/issues/1160)) ([7392e31](https://github.com/krisarmstrong/seed/commit/7392e3179538406e62ef95ce25f9cb95a7cd9e2e))
* **license:** add feature-gating framework ([#1153](https://github.com/krisarmstrong/seed/issues/1153)) ([cc6a1fa](https://github.com/krisarmstrong/seed/commit/cc6a1fa9298ff24c17f93e1f4252ce2da863d19a))
* **license:** gate /harvest/export and ReportsPage on export_csv_json (PR-B2) ([#1156](https://github.com/krisarmstrong/seed/issues/1156)) ([a41567a](https://github.com/krisarmstrong/seed/commit/a41567a5eb2c99f1bbad92eb91da86ded2880109))
* **license:** gate /sap/health-checks/anomalies on anomaly_detection (PR-B3) ([#1158](https://github.com/krisarmstrong/seed/issues/1158)) ([dff5269](https://github.com/krisarmstrong/seed/commit/dff5269ea815128b809b2175ebb9845cb9cccce1))
* **license:** gate AirMapper baseline-diff import behind Pro tier (PR-B1) ([#1157](https://github.com/krisarmstrong/seed/issues/1157)) ([05ef48b](https://github.com/krisarmstrong/seed/commit/05ef48b931d46d957231d9fb4957db80084c1c4a))
* **license:** gate path_analysis (Roots) behind Pro tier (PR-B5) ([#1155](https://github.com/krisarmstrong/seed/issues/1155)) ([550f088](https://github.com/krisarmstrong/seed/commit/550f0882923117fa6eae050e4b9d713b6ffacff9))
* **license:** gate shell active-scan endpoints on compliance_advanced (PR-B4) ([#1159](https://github.com/krisarmstrong/seed/issues/1159)) ([e43dab1](https://github.com/krisarmstrong/seed/commit/e43dab17e516f3193862fe0924f652840a5353ed))


### Bug Fixes

* **e2e:** bulk-replace brittle heading regexes with getByTestId ([#1162](https://github.com/krisarmstrong/seed/issues/1162)) ([22f9c06](https://github.com/krisarmstrong/seed/commit/22f9c067623f14036b90f2a24704456ec9efbb74))
* **e2e:** use data-testid for auth login + page header selectors ([#1161](https://github.com/krisarmstrong/seed/issues/1161)) ([f6a0848](https://github.com/krisarmstrong/seed/commit/f6a0848a48cdae0a6d5a28f55f04290cc3972c50))
* **ui:** Add data-testid card + update e2e selector (kill last pre-existing E2E flake) ([#1154](https://github.com/krisarmstrong/seed/issues/1154)) ([e5293dc](https://github.com/krisarmstrong/seed/commit/e5293dcd871907ca3b9a4f3c25fca640a88cdbb2))

## [0.197.1](https://github.com/krisarmstrong/seed/compare/v0.197.0...v0.197.1) (2026-05-26)


### Bug Fixes

* **e2e,test:** repair v1-API URL drift + EventSource polyfill ([#1146](https://github.com/krisarmstrong/seed/issues/1146)) ([972f1e3](https://github.com/krisarmstrong/seed/commit/972f1e3fec89e74ed1dabd16eeb7fc214ec8b478))
* **license:** add RWMutex to Manager for safe concurrent access ([#1152](https://github.com/krisarmstrong/seed/issues/1152)) ([810cfd9](https://github.com/krisarmstrong/seed/commit/810cfd9ead9d4d13b17e1a43909f4e5798f0bfcc))
* **scripts:** clean up all shellcheck warnings + pin severity=warning ([#1144](https://github.com/krisarmstrong/seed/issues/1144)) ([0be82a4](https://github.com/krisarmstrong/seed/commit/0be82a4e80f9f9683debf69563e5baea7a0ab500))

## [0.197.0](https://github.com/krisarmstrong/seed/compare/v0.196.0...v0.197.0) (2026-05-25)


### Features

* **api:** add decodeJSONStrict + HandlerContext.DecodeJSONOrFail ([#1125](https://github.com/krisarmstrong/seed/issues/1125)) ([15cd859](https://github.com/krisarmstrong/seed/commit/15cd8590b96f39931a69f2d29091e3aae9449fe2)), closes [#1100](https://github.com/krisarmstrong/seed/issues/1100)
* **api:** add go-playground/validator + tags on hot DTOs ([#1132](https://github.com/krisarmstrong/seed/issues/1132)) ([15a2ce1](https://github.com/krisarmstrong/seed/commit/15a2ce185f3ca6a980d406fd66d7987102fd82cd))
* **api:** port invopop/jsonschema generator from NIAC ([#1135](https://github.com/krisarmstrong/seed/issues/1135)) ([6babf2c](https://github.com/krisarmstrong/seed/commit/6babf2cdfc6bc755498577cfec12c6c14fe32d4b))
* **canopy/survey:** validate AirMapper .serial JSON with valibot ([#1133](https://github.com/krisarmstrong/seed/issues/1133)) ([2839cec](https://github.com/krisarmstrong/seed/commit/2839cec96d73688af3d378889f37f000927c8a05)), closes [#1106](https://github.com/krisarmstrong/seed/issues/1106)
* **ui:** generate TypeScript types from JSON Schemas ([#1137](https://github.com/krisarmstrong/seed/issues/1137)) ([c259663](https://github.com/krisarmstrong/seed/commit/c25966389b37158379f9a5e355cf238932079451))
* **ui:** validate SSE frames with valibot in useSse ([#1134](https://github.com/krisarmstrong/seed/issues/1134)) ([8b92a0d](https://github.com/krisarmstrong/seed/commit/8b92a0d2229b17566c0773d2661612ec1aad9377)), closes [#1107](https://github.com/krisarmstrong/seed/issues/1107)


### Bug Fixes

* **ci:** add .gitkeep to internal/api/ui + remove vite emptyOutDir ([#1118](https://github.com/krisarmstrong/seed/issues/1118)) ([2459473](https://github.com/krisarmstrong/seed/commit/2459473ef2d724445063fa19697a4bafb1e08b81))
* **ci:** inject UIBuildHash ldflag (Universal Build Contract) ([#1119](https://github.com/krisarmstrong/seed/issues/1119)) ([a1b1bc3](https://github.com/krisarmstrong/seed/commit/a1b1bc30ce9e5c8d2dc9e8646ecc3e5df8a5f330))
* **ci:** verify UIBuildHash embedded in built binary ([#1123](https://github.com/krisarmstrong/seed/issues/1123)) ([393e9f5](https://github.com/krisarmstrong/seed/commit/393e9f52db51d4e8ef6eea3c69fd572dec3b9ab7))
* **docs:** correct PR template 'cd web' -&gt; 'cd ui' ([#1120](https://github.com/krisarmstrong/seed/issues/1120)) ([cd6c4b6](https://github.com/krisarmstrong/seed/commit/cd6c4b693b352ebf584e4a7b20c69c88ce4062d0))
* **ui:** enable erasableSyntaxOnly + refactor logger.ts TS-only syntax ([#1127](https://github.com/krisarmstrong/seed/issues/1127)) ([b667587](https://github.com/krisarmstrong/seed/commit/b667587664de09378366b41ce7159d7b480a3384)), closes [#1122](https://github.com/krisarmstrong/seed/issues/1122)

## [0.196.0](https://github.com/krisarmstrong/seed/compare/v0.195.0...v0.196.0) (2026-05-25)


### Features

* **api:** add personal-access tokens for programmatic API access (Pro tier) ([#1096](https://github.com/krisarmstrong/seed/issues/1096)) ([15bb20c](https://github.com/krisarmstrong/seed/commit/15bb20c204b742f37b037c8b93ae947c3d55a53b))
* **license:** add offline license framework with trial and keygen contract ([#1095](https://github.com/krisarmstrong/seed/issues/1095)) ([3f23b27](https://github.com/krisarmstrong/seed/commit/3f23b2704d853722edbcb8f918f5c630d863c1f2))
* **ui:** add Settings → API Tokens panel with Pro-gated mint UX ([#1098](https://github.com/krisarmstrong/seed/issues/1098)) ([ffeac16](https://github.com/krisarmstrong/seed/commit/ffeac162d582970bebd9123abc3eacb68efecbc3))


### Bug Fixes

* **netif:** parallelize per-interface scoring in detector.DetectAll ([#1097](https://github.com/krisarmstrong/seed/issues/1097)) ([eed5979](https://github.com/krisarmstrong/seed/commit/eed59799be5e7c12fafdf41bd21ac0b6237e3040))
* **security:** Real-code fixes for all 27 seed gosec issues ([#1070](https://github.com/krisarmstrong/seed/issues/1070)) ([#1090](https://github.com/krisarmstrong/seed/issues/1090)) ([8bb115e](https://github.com/krisarmstrong/seed/commit/8bb115e0a3941e97d1648ad92e9c09b5509d44be))
* **ui:** add data-testid + aria-label to theme quick-toggle button ([#1109](https://github.com/krisarmstrong/seed/issues/1109)) ([6f44a6f](https://github.com/krisarmstrong/seed/commit/6f44a6f2faef3bbe384bcce5806cf95f00413698))


### Performance Improvements

* **e2e:** bump CI workers 1-&gt;2 and retries 2-&gt;1 ([#1072](https://github.com/krisarmstrong/seed/issues/1072)) ([#1080](https://github.com/krisarmstrong/seed/issues/1080)) ([fcefbe6](https://github.com/krisarmstrong/seed/commit/fcefbe682bcc11226eab961813aa9e07d050634c))

## [0.195.0](https://github.com/krisarmstrong/seed/compare/v0.194.0...v0.195.0) (2026-05-22)


### Features

* **theme:** adopt botanical-earth surface palette (Phase 4) ([ba20ddd](https://github.com/krisarmstrong/seed/commit/ba20dddd9aa47252665ede817e99e31a4fc54fa4))
* **theme:** Apply 2026-05-22 brand audit — botanical-earth + Seed identity ([4b041d8](https://github.com/krisarmstrong/seed/commit/4b041d805a1ef89ffc7dd3a7e8094a1ee9fb81dc))
* **theme:** fix button contrast against constant brand anchor (Phase 7) ([16650ed](https://github.com/krisarmstrong/seed/commit/16650ed81c5c18828fd4fdefd0d2016f90e300ec))
* **theme:** lock brand anchor to seed-500 constant across modes (Phase 5) ([2693d6e](https://github.com/krisarmstrong/seed/commit/2693d6e0b2be617c985d565d5537ccf3b282bae1))
* **theme:** self-host Inter + JetBrains Mono via [@fontsource-variable](https://github.com/fontsource-variable) (Phase 2) ([cbd0268](https://github.com/krisarmstrong/seed/commit/cbd026822ef29cc5cc53d70f81eac420d68914a8))
* **theme:** swap status palette to canonical brand-tied anchors (Phase 1) ([4334ef4](https://github.com/krisarmstrong/seed/commit/4334ef4520f364cbedbf2cb85c3eaff43187714c))

## [0.194.0](https://github.com/krisarmstrong/seed/compare/v0.193.1...v0.194.0) (2026-05-22)


### Features

* **stories:** activate a11y addon + fix decorator (Wave 5 / seed-W5-3) ([#1063](https://github.com/krisarmstrong/seed/issues/1063)) ([97fbc3e](https://github.com/krisarmstrong/seed/commit/97fbc3ec7b074734d93969a9072f6e916a8936db))


### Bug Fixes

* **auth+e2e:** stabilize auth.spec + dashboard.spec for [@smoke](https://github.com/smoke) ([#1053](https://github.com/krisarmstrong/seed/issues/1053)) ([#1065](https://github.com/krisarmstrong/seed/issues/1065)) ([d48943b](https://github.com/krisarmstrong/seed/commit/d48943bc4043e7c871f9d5f421dac122072e6cd7))
* **e2e:** Broaden smoke filter to exclude 404/Failed-to-load-resource ([#1068](https://github.com/krisarmstrong/seed/issues/1068)) ([571ef76](https://github.com/krisarmstrong/seed/commit/571ef7618cd5724d972d70c7f670bf00082f4deb))
* **lint:** disable noShadow in stories (Storybook decorator convention) ([#1067](https://github.com/krisarmstrong/seed/issues/1067)) ([3822887](https://github.com/krisarmstrong/seed/commit/38228872e13c66b72c8fb48ce10d73a240626838))

## [0.193.1](https://github.com/krisarmstrong/seed/compare/v0.193.0...v0.193.1) (2026-05-21)


### Bug Fixes

* **e2e:** bypass login modal for non-auth specs and lift rate limit for CI ([#1049](https://github.com/krisarmstrong/seed/issues/1049)) ([bd98c6b](https://github.com/krisarmstrong/seed/commit/bd98c6b6f2571b20e97e516c5643a15b8018d55b))
* **ui:** Version every backend fetch under /api/v1/* (P0 silent auth failure) ([#1050](https://github.com/krisarmstrong/seed/issues/1050)) ([0c6b68a](https://github.com/krisarmstrong/seed/commit/0c6b68a9d6cdbd92d6340106ea71477d1bc74aad))

## [0.193.0](https://github.com/krisarmstrong/seed/compare/v0.192.0...v0.193.0) (2026-05-20)


### Features

* **auth:** Argon2id password hashing + zxcvbn strength + HIBP breach check (Wave 2) ([#1047](https://github.com/krisarmstrong/seed/issues/1047)) ([b746151](https://github.com/krisarmstrong/seed/commit/b746151fe0d79ff20f654f831a63a28f7ed79709))
* **auth:** argon2id totp mfa + webauthn passkeys (wave 3) ([#1048](https://github.com/krisarmstrong/seed/issues/1048)) ([d8749b7](https://github.com/krisarmstrong/seed/commit/d8749b7ab386dc22adbb332f002f9e330ed6ebd9))
* **ci:** Add provenance_only mode for SLSA backfill ([#75](https://github.com/krisarmstrong/seed/issues/75)) ([#1040](https://github.com/krisarmstrong/seed/issues/1040)) ([ef45f8f](https://github.com/krisarmstrong/seed/commit/ef45f8f056cdec57aa58c3f18c5ef92a0af5ec13))
* **tls:** Trust-store install UX + cert fingerprint + 308 redirect (Wave 1) ([#1046](https://github.com/krisarmstrong/seed/issues/1046)) ([efcfa12](https://github.com/krisarmstrong/seed/commit/efcfa12e3970884fe46d72c5db172fbbf6c1356e))


### Bug Fixes

* **ci:** add target_tag input to SLSA backfill ([#75](https://github.com/krisarmstrong/seed/issues/75) follow-up) ([#1042](https://github.com/krisarmstrong/seed/issues/1042)) ([c946a2c](https://github.com/krisarmstrong/seed/commit/c946a2cce5f3085141cb102c6baba8fd5ae45f45))
* **ci:** unescape apostrophe in target_tag description ([#1043](https://github.com/krisarmstrong/seed/issues/1043)) ([2238293](https://github.com/krisarmstrong/seed/commit/22382930a919a441316627b4e7b7b5f96e77e22a))

## [0.192.0](https://github.com/krisarmstrong/seed/compare/v0.191.2...v0.192.0) (2026-05-19)


### Features

* Graceful port fallback when canonical port is in use ([#69](https://github.com/krisarmstrong/seed/issues/69)) ([#1038](https://github.com/krisarmstrong/seed/issues/1038)) ([4327f97](https://github.com/krisarmstrong/seed/commit/4327f97cac3e939ed8c8626bd35a5eb73d55539f))


### Bug Fixes

* **setup:** point wizard at /api/v1/setup/* (was /api/setup/*) ([#1033](https://github.com/krisarmstrong/seed/issues/1033)) ([bc724bd](https://github.com/krisarmstrong/seed/commit/bc724bdf510c5794b092f71513d1b70b5cd46933))

## [0.191.2](https://github.com/krisarmstrong/seed/compare/v0.191.1...v0.191.2) (2026-05-18)


### Bug Fixes

* **release:** Correct stale goreleaser-config header comments ([#1026](https://github.com/krisarmstrong/seed/issues/1026)) ([3eae712](https://github.com/krisarmstrong/seed/commit/3eae712a7852a5449886dbb6d6f0b14784cbcb8d))

## [0.191.1](https://github.com/krisarmstrong/seed/compare/v0.191.0...v0.191.1) (2026-05-18)


### Bug Fixes

* **release:** Replace broken SLSA generator with attest-build-provenance ([#1023](https://github.com/krisarmstrong/seed/issues/1023)) ([1eec860](https://github.com/krisarmstrong/seed/commit/1eec860cc2866a8e576ce04c279005319e786645))

## [0.191.0](https://github.com/krisarmstrong/seed/compare/v0.190.0...v0.191.0) (2026-05-18)


### Features

* **ui:** storybook stories for phase B UI primitives ([#1021](https://github.com/krisarmstrong/seed/issues/1021)) ([56b04e7](https://github.com/krisarmstrong/seed/commit/56b04e7a8e6f9d8fd3d0b83246a0c4ea0ed56fbc))

## [0.190.0](https://github.com/krisarmstrong/seed/compare/v0.189.1...v0.190.0) (2026-05-18)


### Features

* **make:** add capability-aware dev-run target ([#1018](https://github.com/krisarmstrong/seed/issues/1018)) ([3d26875](https://github.com/krisarmstrong/seed/commit/3d26875f9afac36f6ca76ad6019e0bb2dfda1ddc))

## [0.189.1](https://github.com/krisarmstrong/seed/compare/v0.189.0...v0.189.1) (2026-05-18)


### Bug Fixes

* **ui:** unit tests handle Phase A sidebar buttons ([e9ff155](https://github.com/krisarmstrong/seed/commit/e9ff1558be5f7a5b6c76ef486d5d67d01130aeff))

## [0.189.0](https://github.com/krisarmstrong/seed/compare/v0.188.1...v0.189.0) (2026-05-18)


### Features

* **ui:** comprehensive tooltip parity — improve ~8 tooltips on key icon-only actions ([3b39977](https://github.com/krisarmstrong/seed/commit/3b3997753d33060e3a4a8aadb92deadf8d06faec))

## [0.188.1](https://github.com/krisarmstrong/seed/compare/v0.188.0...v0.188.1) (2026-05-17)


### Bug Fixes

* **ci:** bump Dockerfile go-build to golang:1.26-bookworm ([65c237e](https://github.com/krisarmstrong/seed/commit/65c237ef812d12bf44709b1007bfb611581fa737))
* **ci:** copy internal/i18n/locales into ui-build stage ([6737eed](https://github.com/krisarmstrong/seed/commit/6737eed6bc5f0a266baa6a676fbc456af61b45bc))
* **ci:** delete stale ui/vite.config.js (hand-maintained duplicate) ([d59f447](https://github.com/krisarmstrong/seed/commit/d59f4475a09ce0833a72793e3eb3610e246d5ad2))

## [0.188.0](https://github.com/krisarmstrong/seed/compare/v0.187.1...v0.188.0) (2026-05-17)


### Features

* **security:** guest network isolation audit ([#397](https://github.com/krisarmstrong/seed/issues/397)) ([#1003](https://github.com/krisarmstrong/seed/issues/1003)) ([81be6a8](https://github.com/krisarmstrong/seed/commit/81be6a8e9342994d4e8756b900b564d2f7102465))


### Bug Fixes

* **auth:** clear stale state, gate setup completion, match SSO contract ([#996](https://github.com/krisarmstrong/seed/issues/996)) ([e6280cf](https://github.com/krisarmstrong/seed/commit/e6280cf4edf9d4084fde127f5e0a76fd8ddc26a8))
* **setup:** enforce password complexity rules with live checklist ([#997](https://github.com/krisarmstrong/seed/issues/997)) ([073eb35](https://github.com/krisarmstrong/seed/commit/073eb35563e30e4f19f8fefc044e1d36347f9614))
* **survey:** client-side validation for ids, coords, floorplan size ([#999](https://github.com/krisarmstrong/seed/issues/999)) ([83ad1e9](https://github.com/krisarmstrong/seed/commit/83ad1e99a8d942c73d776f42f258a57fbf9d1ed7))
* **survey:** persist AirMapper-imported placements + criteria ([#727](https://github.com/krisarmstrong/seed/issues/727)) ([#1000](https://github.com/krisarmstrong/seed/issues/1000)) ([acffbd7](https://github.com/krisarmstrong/seed/commit/acffbd7a0e5adf3fa235a3d6a2b35ab72a8d5010))

## [0.187.1](https://github.com/krisarmstrong/seed/compare/v0.187.0...v0.187.1) (2026-05-16)


### Bug Fixes

* **ui:** gate Cable Test card on link absence ([#740](https://github.com/krisarmstrong/seed/issues/740)) ([fa5e028](https://github.com/krisarmstrong/seed/commit/fa5e0280b2643724bb7a5b1755137495ec517e54))

## [0.186.0](https://github.com/krisarmstrong/seed/compare/v0.185.13...v0.186.0) (2026-05-16)


### Features

* **ci:** restore Windows ARM64 in release matrix ([#944](https://github.com/krisarmstrong/seed/issues/944)) ([de8c595](https://github.com/krisarmstrong/seed/commit/de8c5957160214aba3d1ff2bf143e357ef49044a))
* implement Universal Build Contract for seed ([#946](https://github.com/krisarmstrong/seed/issues/946)) ([0c6870f](https://github.com/krisarmstrong/seed/commit/0c6870f7313e0981ce393194a0dd930c261c0653))


### Bug Fixes

* **ci:** pre-commit hook masks failing tests ([#947](https://github.com/krisarmstrong/seed/issues/947)) ([e8840f8](https://github.com/krisarmstrong/seed/commit/e8840f8db66f13bd07fb24feb4f6680b29689ebd))

## [0.185.13](https://github.com/krisarmstrong/seed/compare/v0.185.12...v0.185.13) (2026-05-15)


### Bug Fixes

* **ci:** stabilize seed release artifact matrix ([cd9b368](https://github.com/krisarmstrong/seed/commit/cd9b368df37ab223921748a435871fb97184a641))

## [0.185.12](https://github.com/krisarmstrong/seed/compare/v0.185.11...v0.185.12) (2026-05-14)


### Bug Fixes

* **ci:** skip seed docker publish without dockerfile ([8e1a075](https://github.com/krisarmstrong/seed/commit/8e1a075ba946c7fd1ea0b2618272e35a19194b56))

## [0.185.11](https://github.com/krisarmstrong/seed/compare/v0.185.10...v0.185.11) (2026-05-14)


### Bug Fixes

* **ci:** align seed setup e2e with current UI ([2505626](https://github.com/krisarmstrong/seed/commit/25056260412df6c420dba4ac4102d7ab3a31ff5b))
* **ci:** align seed validation steps ([34c03bb](https://github.com/krisarmstrong/seed/commit/34c03bb5fe5ccbc61989bcf1ee0e516d59e623a7))
* **ci:** allow MPL npm dependencies ([07f5e24](https://github.com/krisarmstrong/seed/commit/07f5e241da445e10400a30125621de2896e5deca))
* **ci:** build seed amd64 before arm64 deps ([774536b](https://github.com/krisarmstrong/seed/commit/774536b223205131a2b976b57f4623c6f15067ba))
* **ci:** exclude private npm packages from license scan ([ec78b14](https://github.com/krisarmstrong/seed/commit/ec78b14607daf21050ac8751962abcf147e8a46d))
* **ci:** fetch full history for security scans ([f2d00e4](https://github.com/krisarmstrong/seed/commit/f2d00e492814e6f2492e08aad6ca16e77e26fd21))
* **ci:** format tracked go sources only ([bbb36f0](https://github.com/krisarmstrong/seed/commit/bbb36f0ef63ba98539d6037a7c1470d89b64c8ba))
* **ci:** install arm64 kernel headers for seed builds ([e9a72a9](https://github.com/krisarmstrong/seed/commit/e9a72a9a43fefc1df71b08b0f8d22ebc705f9296))
* **ci:** keep seed lighthouse gate focused ([976b507](https://github.com/krisarmstrong/seed/commit/976b507ff1113c2573bed96a70bb423e6cda85ef))
* **ci:** keep seed setup e2e focused ([fdecc42](https://github.com/krisarmstrong/seed/commit/fdecc42b3ec5b48ba7e5f66c583d2371eacde3d6))
* **ci:** prepare assets before backend validation ([42fa3fd](https://github.com/krisarmstrong/seed/commit/42fa3fd57a6016473fe3747a24bfdcc18edc2454))
* **ci:** prepare seed data dir for browser jobs ([aab9b37](https://github.com/krisarmstrong/seed/commit/aab9b378c6586c86e0b0660ac7cd274473cbb777))
* **ci:** repair buildpacks project metadata ([863b7c7](https://github.com/krisarmstrong/seed/commit/863b7c7b4ee52411b49cf2eef79bad7c8a2116b6))
* **ci:** repair label sync workflow ([8711e8a](https://github.com/krisarmstrong/seed/commit/8711e8ab07960cdc6ada9951777c078973fcff61))
* **ci:** report seed gosec findings ([ce9b018](https://github.com/krisarmstrong/seed/commit/ce9b0186cb287e67236b1a42d71d0d1edf87f61a))
* **ci:** resolve seed validation blockers ([d34a4cf](https://github.com/krisarmstrong/seed/commit/d34a4cf96d76d584aefb432f68087e0fee2319f4))
* **ci:** scope seed browser smoke tests ([a7043f2](https://github.com/krisarmstrong/seed/commit/a7043f2207d104699813ac0a68ef90c949e8ab11))
* **ci:** scope seed license checks ([fbb9c7b](https://github.com/krisarmstrong/seed/commit/fbb9c7b34577882231f20ffadf41c667be4c5845))
* **ci:** skip seed docker publish without dockerfile ([fbd0962](https://github.com/krisarmstrong/seed/commit/fbd096287786d75e35c92d97e2da721d014e7989))
* **ci:** stabilize automated validation ([c822698](https://github.com/krisarmstrong/seed/commit/c8226987bce86539e8ffdc9647b0f418db860ece))
* **ci:** stabilize seed backend suite ([c92d728](https://github.com/krisarmstrong/seed/commit/c92d728558a652fea4c3f0294a1116b22b1fdf02))
* **ci:** stabilize seed backend tests ([d4cb236](https://github.com/krisarmstrong/seed/commit/d4cb236bd46eea39d0e2b0b8686101e1f9fa69e8))
* **ci:** stabilize seed reporting gates ([21edd25](https://github.com/krisarmstrong/seed/commit/21edd2572f4ed8548a0892325959c500d595f668))
* **ci:** use compatible labeler action ([92fed97](https://github.com/krisarmstrong/seed/commit/92fed972599e8cba169c5e1f284c2158488bbd04))
* **ci:** use labeler yaml format ([4629c5f](https://github.com/krisarmstrong/seed/commit/4629c5f7b2f36a799622fa4119ffbf59d776d6da))
* **ci:** use target dependencies for seed arm build ([1bf940f](https://github.com/krisarmstrong/seed/commit/1bf940f6cc63e8a758c9a38a03f462bd2693251b))
* **ci:** use writable seed config for browser jobs ([7a7a40b](https://github.com/krisarmstrong/seed/commit/7a7a40b8382d767e9b5fee3ba51f2229aed348be))
* **services:** reject dhcp tests for missing interfaces ([d205b88](https://github.com/krisarmstrong/seed/commit/d205b88f199ac8afb5848b7dfc095d8736d9b24f))

## [0.12.1](https://github.com/krisarmstrong/seed/compare/v0.12.0...v0.12.1) (2025-12-09)

### Bug Fixes

- **ci:** move libpcap-dev install to backend job for golangci-lint
  ([298d305](https://github.com/krisarmstrong/seed/commit/298d30511d4faaf900e0caf43fb3511eb75a20e6))
- **ci:** remove 'shadow' linter from .golangci.yml
  ([24ed597](https://github.com/krisarmstrong/seed/commit/24ed597ca9cb01d5d266f3408437243635eaa060))
- **ci:** remove accidental automerge.yml
  ([33a2b3f](https://github.com/krisarmstrong/seed/commit/33a2b3f76eb6c0e7d77b04da4c469bd5bc62b89b))
- **ci:** update golangci-lint version and format code
  ([5e58e96](https://github.com/krisarmstrong/seed/commit/5e58e964055fc884a1064cec71e051f060214d4c))
- **ci:** upgrade golangci-lint-action to v6
  ([2496c06](https://github.com/krisarmstrong/seed/commit/2496c060114d726daba19579034ec335159e6007))
- **ci:** use goinstall for golangci-lint to resolve go version incompatibility
  ([1ecd63f](https://github.com/krisarmstrong/seed/commit/1ecd63f988c010966931598c6f7ac55c6e82da70))
- **frontend:** debug eslint tsconfig path
  ([c86ab94](https://github.com/krisarmstrong/seed/commit/c86ab9493bec0d525affb96a05340147d6327a65))
- **frontend:** remove parserOptions.project from eslint config
  ([5a4d710](https://github.com/krisarmstrong/seed/commit/5a4d710f6c34fcc8343ff9838b52345e3d19bfd6))
- make DNS tester thread-safe for race tests
  ([31d74bf](https://github.com/krisarmstrong/seed/commit/31d74bfec7793b26d74d9bc02af616a9afa7980d))
- **release:** remove deprecated inputs from release-please config
  ([a602821](https://github.com/krisarmstrong/seed/commit/a6028217a9036068516b4f34ca468665a66957e8))

## [0.12.0](https://github.com/krisarmstrong/seed/compare/v0.11.9...v0.12.0) (2025-12-08)

### Features

- **release:** add debian packaging and systemd service
  ([bd1ed1a](https://github.com/krisarmstrong/seed/commit/bd1ed1a38430ee3344bc390850c90468791d7ba3))
- **release:** add docker containerization
  ([0b865ce](https://github.com/krisarmstrong/seed/commit/0b865cee356d3cc491247517567dcf918d0f9e5e))
- **release:** add fedora rpm packaging
  ([9353217](https://github.com/krisarmstrong/seed/commit/93532173f2fbf112cfbb0e5cf1dbacdc48d7383f))
- **web:** upgrade react to v19
  ([dec0cb9](https://github.com/krisarmstrong/seed/commit/dec0cb9deaa215cbc8b332b5760e9f5bf9198951))

### Bug Fixes

- **ci:** explicitly pass GITHUB_TOKEN to release-please
  ([f1f183e](https://github.com/krisarmstrong/seed/commit/f1f183e15108495e1cf15f93817ba1c5ae2075ef))
- **ci:** update golangci-lint to a compatible version
  ([8f97797](https://github.com/krisarmstrong/seed/commit/8f977974f47c6dc084177dd17c6b5e3c52c03c5c))
- **ci:** use PAT for release-please
  ([c0da65e](https://github.com/krisarmstrong/seed/commit/c0da65eeba1543de7a6bb58e0e2c8bf8a8943856))
- **frontend:** correct eslint tsconfig path
  ([31fe551](https://github.com/krisarmstrong/seed/commit/31fe55141d4932ae0284ace5cb169eebe60e547f))

## [Unreleased]

## [0.1.0] - 2025-12-03

### Added

#### Backend (Go)

- HTTP/HTTPS server with auto-generated self-signed TLS certificates
- WebSocket server for real-time card updates with heartbeat/ping-pong
- JWT authentication with bcrypt password hashing
- Network interface detection and management
- Configuration loading from YAML with sensible defaults
- Graceful shutdown handling

#### Frontend (React + TypeScript)

- WebSocket hook with auto-reconnect and connection status
- Authentication hook with login/logout flow
- Card component system with status indicators (green/yellow/red)
- 8 diagnostic cards: Link, Cable, VLAN, Switch, Wi-Fi, DHCP, DNS, Gateway
- Login form with default credentials hint
- Connection status indicator in header
- Responsive grid layout (mobile-friendly)
- WiFi Vigilante color scheme (dark mode default)

#### Infrastructure

- CI/CD pipeline with GitHub Actions
- Security scanning with CodeQL
- Dependabot for automated dependency updates
- Conventional commits enforcement
- BSL 1.1 license (converts to Apache 2.0 on 2029-12-01)

---

## [0.0.0] - 2025-12-02

### Added

- Initial project structure
- Project plan and architecture documentation

---

For detailed commit history, see: https://github.com/krisarmstrong/seed/commits/main
