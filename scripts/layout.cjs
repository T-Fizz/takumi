// Local smoke against an installed Chrome. Run from the repository root.
const {chromium} = require('../build/layout-test/node_modules/playwright-core')
const assert = require('node:assert/strict')
const {pathToFileURL}=require('node:url')

async function smoke() {
  const browser=await chromium.launch({channel:"chrome",headless:true})
  try {
    for (const width of [320,390,1280]) {
      const page=await browser.newPage({viewport:{width,height:800},offline:true})
      await page.goto(pathToFileURL('private-preview/site/index.html').href)
      assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
      const links=page.locator("a")
      for (let i=0;i<await links.count();i++) {
        await page.keyboard.press('Tab')
        assert.ok(await links.nth(i).evaluate(node=>node===document.activeElement && getComputedStyle(node).outlineStyle!=="none"))
      }
      await page.locator("a[href='#demo']").click()
      assert.ok(page.url().endsWith("#demo"))
      await page.close()
      console.log(width,"px passed")
    }
  } finally {
    await browser.close()
  }
}
smoke().catch(error=>{console.error(error);process.exitCode=1})
