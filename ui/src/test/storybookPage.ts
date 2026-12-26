/**
 * Keeps the Storybook run's browser page at one size.
 *
 * Before each story Vitest resizes the iframe that shows it, and the browser
 * page around it as well. On a busy machine Chromium at times stops drawing
 * after the page's resize, and the story waits until it times out. A story sees
 * only its iframe, so the page can stay as it is.
 *
 * The types are structural for the reason storybookStall.ts gives.
 */

/** Vitest's own command for the page's size; the iframe is sized elsewhere. */
const COMMAND = '__vitest_viewport';

/** Larger than any story, or the part outside the page could not be clicked. */
const PAGE = { width: 1440, height: 1100 };

interface Size {
  width: number;
  height: number;
}

interface Browser {
  commands: object;
  registerCommand(name: string, command: (context: unknown, size: Size) => void): void;
}

interface Provider {
  providerFactory(project: never): unknown;
}

/** The provider for `test.browser`: pass `playwright` of `@vitest/browser-playwright`. */
export function steadyPage<P extends Provider>(
  playwright: (options: { contextOptions: { viewport: Size } }) => P,
): P {
  const provider = playwright({ contextOptions: { viewport: PAGE } });
  const make = provider.providerFactory;
  return {
    ...provider,
    providerFactory: (project: never) => {
      const made = make(project);
      // Making the provider registers its commands, so this comes after it.
      const { browser } = project as { browser: Browser };
      if (!(COMMAND in browser.commands)) {
        throw new Error(`steadyPage: Vitest has no command ${COMMAND} any more`);
      }
      browser.registerCommand(COMMAND, (_, { width, height }) => {
        if (width > PAGE.width || height > PAGE.height) {
          throw new Error(
            `steadyPage: a story of ${width}x${height} does not fit the page of ${PAGE.width}x${PAGE.height}`,
          );
        }
      });
      return made;
    },
  };
}
