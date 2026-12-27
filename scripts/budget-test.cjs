const assert = require('node:assert/strict')

// 两个窗口读到同一个空账期，只有第一个页面可以直接保存。
module.exports = async function verifyBudget(session,page) {
  const second = await session.newPage()
  await second.goto(page.url())
  await second.getByLabel('统计月份').fill('2001-01')
  await second.getByText('该月未设置预算。').waitFor()
  const save = target => target.getByRole('button',{name:'保存预算',exact:true})
  await page.getByLabel('月预算').fill('150.25')
  await save(page).click()
  await page.getByText(/剩余 ¥150.25/).waitFor()
  await second.getByLabel('月预算').fill('0')
  await save(second).click()
  await second.getByText(/剩余 ¥150.25/).waitFor()
  assert.equal(await second.getByLabel('月预算').inputValue(),'0')
  assert.equal(await save(second).isDisabled(),true)
  await second.getByRole('button',{name:/已核对最新预算/}).click()
  await save(second).click()
  await second.getByText(/本月没有可用付费额度/).waitFor()
  await second.close()
}
