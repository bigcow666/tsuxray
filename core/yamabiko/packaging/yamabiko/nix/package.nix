# For nixpkgs: pkgs/by-name/ya/yamabiko/package.nix
{
  lib,
  buildGoModule,
  fetchFromGitHub,
}:

buildGoModule (finalAttrs: {
  pname = "yamabiko";
  version = "{{VERSION}}";

  src = fetchFromGitHub {
    owner = "AFK-in-RL";
    repo = "yamabiko";
    tag = "v${finalAttrs.version}";
    # nix-prefetch-url --unpack https://github.com/AFK-in-RL/yamabiko/archive/refs/tags/v{{VERSION}}.tar.gz
    hash = "{{NIX_SRC_HASH}}";
  };

  # The first build with lib.fakeHash here prints the right one.
  vendorHash = "{{NIX_VENDOR_HASH}}";

  subPackages = [ "cmd/yamabiko" ];

  env.CGO_ENABLED = 0;
  ldflags = [
    "-s"
    "-w"
    "-X github.com/AFK-in-RL/tsubasa/version.Version=${finalAttrs.version}"
  ];

  meta = {
    description = "Client for tsubasa tunnels, with split routing by address, name and application";
    homepage = "https://github.com/AFK-in-RL/yamabiko";
    changelog = "https://github.com/AFK-in-RL/yamabiko/releases/tag/v${finalAttrs.version}";
    license = {
      shortName = "polyform-noncommercial-100";
      fullName = "PolyForm Noncommercial License 1.0.0";
      spdxId = "PolyForm-Noncommercial-1.0.0";
      url = "https://polyformproject.org/licenses/noncommercial/1.0.0/";
      free = false;
      redistributable = true;
    };
    mainProgram = "yamabiko";
    platforms = lib.platforms.linux;
    maintainers = [ ]; # {{NIX_MAINTAINER}}
  };
})
