{
  lib,
  buildGoLatestModule,
  makeWrapper,
  avahi,
  ffmpeg,
  node,
  player,
  ytdlp,
  version,
}:

buildGoLatestModule {
  pname = "skaldi";
  inherit version;

  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../cmd
      ../internal
      ../web
      ../go.mod
    ];
  };

  vendorHash = null;

  subPackages = [ "cmd/skaldi" ];
  ldflags = [
    "-s"
    "-w"
    "-X main.version=${version}"
    "-X github.com/reuski/skaldi/internal/bootstrap.packagedYtDlp=${lib.getExe ytdlp}"
    "-X github.com/reuski/skaldi/internal/bootstrap.packagedNode=${lib.getExe node}"
  ];

  nativeBuildInputs = [ makeWrapper ];

  postInstall = ''
    wrapProgram $out/bin/skaldi \
      --prefix PATH : ${lib.makeBinPath [ player ffmpeg avahi ]}
  '';

  meta = {
    description = "Self-hosted network jukebox: one Go binary, embedded web UI";
    homepage = "https://github.com/reuski/skaldi";
    license = lib.licenses.agpl3Plus;
    mainProgram = "skaldi";
    platforms = lib.platforms.unix;
  };
}
