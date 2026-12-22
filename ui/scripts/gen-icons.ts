/**
 * Generates every icon Seed ships from src/assets/seed-mark.svg.
 *
 *   npm run gen-icons
 *
 * SeedLogo draws the same file, so replacing it and running this changes the
 * mark everywhere: the app, the browser tab, a phone's home screen, the
 * installed web app, and the macOS, Linux and Windows app menus.
 */
import { copyFileSync, readFileSync, writeFileSync } from 'node:fs';
import { chromium } from '@playwright/test';

const ui = new URL('../', import.meta.url);
const source = new URL('src/assets/seed-mark.svg', ui);
const publicFile = (name: string) => new URL(`public/${name}`, ui);
const { theme_color: background } = JSON.parse(
  readFileSync(publicFile('site.webmanifest'), 'utf8'),
) as { theme_color: string };

const browser = await chromium.launch();
const page = await browser.newPage();

async function png(size: number, fill = 'transparent'): Promise<Buffer> {
  await page.setViewportSize({ width: size, height: size });
  await page.setContent(
    `<style>body{margin:0;background:${fill}}svg{display:block;width:100vw;height:100vh}</style>${readFileSync(source, 'utf8')}`,
  );
  return page.screenshot({ omitBackground: true });
}

/** An .ico holding PNG images, which Windows and browsers have read since Vista. */
async function ico(sizes: readonly number[]): Promise<Buffer> {
  const images = [];
  for (const size of sizes) images.push({ size, data: await png(size) });
  const header = Buffer.alloc(6 + 16 * images.length);
  header.writeUInt16LE(1, 2);
  header.writeUInt16LE(images.length, 4);
  let offset = header.length;
  for (const [i, { size, data }] of images.entries()) {
    const entry = 6 + 16 * i;
    // 256 does not fit the byte; the format writes it as 0.
    header.writeUInt8(size % 256, entry);
    header.writeUInt8(size % 256, entry + 1);
    header.writeUInt16LE(1, entry + 4);
    header.writeUInt16LE(32, entry + 6);
    header.writeUInt32LE(data.length, entry + 8);
    header.writeUInt32LE(offset, entry + 12);
    offset += data.length;
  }
  return Buffer.concat([header, ...images.map(({ data }) => data)]);
}

copyFileSync(source, publicFile('favicon.svg'));
writeFileSync(publicFile('favicon-16x16.png'), await png(16));
writeFileSync(publicFile('favicon-32x32.png'), await png(32));
writeFileSync(publicFile('favicon.ico'), await ico([16, 32, 48]));
// iOS masks the corners itself and paints transparent ones black.
writeFileSync(publicFile('apple-touch-icon.png'), await png(180, background));
writeFileSync(publicFile('android-chrome-192x192.png'), await png(192));
// deploy/macos/build-pkg.sh builds Seed.icns from this one.
writeFileSync(publicFile('android-chrome-512x512.png'), await png(512));
// The MSI's Start-menu shortcut and its entry in the installed apps list.
writeFileSync(new URL('../deploy/windows/seed.ico', ui), await ico([16, 24, 32, 48, 64, 128, 256]));

await browser.close();
