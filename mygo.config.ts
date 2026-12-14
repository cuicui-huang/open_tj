import { readFileSync } from "node:fs";

const version = readFileSync("./VERSION", "utf8").trim();

const macosSigningIdentity = process.env.SIGN_IDENTITY || undefined;
const androidKeystore =
  process.env.ANDROID_KEYSTORE_FILE || process.env.MYGO_ANDROID_KEYSTORE || undefined;
const androidKeyAlias = process.env.ANDROID_KEY_ALIAS || undefined;

export default {
  name: "Open TJ",
  slug: "open-tj",
  identifier: "local.motionvpn.prototype",
  version,
  copyright: "© Open TJ contributors",
  license: "MIT",
  icon: "assets/icon.png",

  devUrl: "http://localhost:5173",
  devCommand: "pnpm --dir frontend dev",
  buildCommand: "pnpm --dir frontend build",
  frontendDist: "frontend/dist",
  bindings: "frontend/src/bindings/mygo.ts",
  out: "build",

  resources: ["licenses", "LICENSE", "THIRD_PARTY_NOTICES.md"],

  macos: {
    minimumSystemVersion: "14.0",
    signingIdentity: macosSigningIdentity,
    formats: ["dmg"],
  },

  android: {
    identifier: "dev.opentj",
    launcherAlias: "dev.opentj.MainActivity",
    minSdk: 26,
    keystore: androidKeystore,
    keyAlias: androidKeyAlias,
    splash: "#f4f7fc",
    splashDark: "#0c111a",
    adaptiveIcon: {
      foreground: "assets/icon.png",
      background: "#007aff",
    },
    gradle: {
      mirror: process.env.GRADLE_MIRROR || undefined,
      networkTimeout: 60000,
    },
  },
};
