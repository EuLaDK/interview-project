const assert = require('node:assert/strict')

module.exports = async function verifySelection(page) {
  const button = name => page.getByRole('button',{name,exact:true})
  await page.locator('nav').getByText('项目文档').click()
  await button('新建文档').click()
  await page.getByLabel('文档名称').fill('选区操作回归')
  await page.getByLabel('可见范围').selectOption('PRIVATE')
  const editor = page.getByRole('textbox',{name:'正文',exact:true})
  const select = async action => {
    if (action === '分析选区影响') {
      await editor.locator('p').first().click({clickCount:3})
    } else {
      await editor.press('Control+a')
    }
    await button(action).click()
  }
  await editor.click()
  await page.keyboard.insertText('允许  导出。验收标准：超时则提示重试')
  await select('润色')
  assert.equal(await page.getByLabel('建议内容').inputValue(),'允许 导出。验收标准：超时则提示重试。')
  await button('替换选中文字').click()
  await editor.getByText('允许 导出。验收标准：超时则提示重试。').waitFor()
  await select('提取需求')
  assert.equal(await page.getByLabel('草稿标题').inputValue(),'允许 导出')
  assert.equal(await page.getByLabel('验收标准（每行一条）').inputValue(),'超时则提示重试。')
  assert.equal(await button('创建草稿并插入卡片').isDisabled(),true)
  await page.getByLabel(/确认以上草稿/).check()
  await button('创建草稿并插入卡片').click()
  await editor.locator('.requirement-node').getByText(/超时则提示重试/).waitFor()
  await select('分析选区影响')
  await page.getByLabel('拟替换的完整需求描述').fill('支持批量导出个人资料。')
  assert.equal(await button('确认提交分析').isDisabled(),true)
  await page.getByLabel(/确认以上提案/).check()
  await button('确认提交分析').click()
  await page.getByRole('link',{name:'在新标签页查看分析'}).waitFor()
  await button('关闭预览').click()
  await button('保存文档').click()
  await page.getByRole('heading',{name:'选区操作回归'}).waitFor()
  await page.reload()
  await page.getByRole('button',{name:'选区操作回归'}).click()
  await page.locator('.requirement-node').getByText(/超时则提示重试/).waitFor()
}
