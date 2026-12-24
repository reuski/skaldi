self:
{ pkgs, ... }:
let
  node = pkgs.nodejs-slim_latest;
in
{
  name = "skaldi";

  nodes.machine = { ... }: {
    imports = [ self.nixosModules.default ];

    services.skaldi = {
      enable = true;
      settings.server.port = 8080;
    };
    services.avahi.enable = true;

    boot.kernelModules = [ "snd-dummy" ];
  };

  testScript = ''
    machine.wait_for_unit("skaldi.service")
    machine.wait_for_open_port(8080)
    machine.succeed("grep -Fq -- \"--js-runtimes 'node:${node}/bin/node'\" /run/skaldi/bin/yt-dlp")
    machine.succeed("curl -fsS -o /tmp/skaldi-index.html http://localhost:8080/")
    machine.succeed("grep -qi skaldi /tmp/skaldi-index.html")
    machine.succeed("""echo '{"id":"probe","title":"probe","url":"https://example.invalid/probe.mp4"}' | /run/skaldi/bin/yt-dlp --ignore-config --simulate --verbose --load-info-json - > /tmp/skaldi-ytdlp.log 2>&1""")
    machine.succeed("grep -Fxq '[debug] JS runtimes: node-${node.version}' /tmp/skaldi-ytdlp.log")
    machine.succeed("grep -Fq 'yt_dlp_ejs-' /tmp/skaldi-ytdlp.log")
  '';
}
