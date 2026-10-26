import {chromium} from '../web/node_modules/playwright/index.mjs';
import {writeFileSync} from 'node:fs';
const browser=await chromium.launch({headless:true});
const results=[];const pageErrors=[];const consoleErrors=[];const artifact='artifacts/citizen-scientist-lab-20261018/';
try{
 const page=await browser.newPage({viewport:{width:1480,height:1050}});page.on('pageerror',e=>pageErrors.push(e.message));page.on('console',e=>{if(e.type()==='error')consoleErrors.push(e.text())});
 const base='http://127.0.0.1:3600';await page.goto(base+'/login');await page.getByLabel('Password or access token').fill(process.env.SCIENCE_TEST_TOKEN??'1234');await page.getByRole('button',{name:'Open workspace'}).click();await page.getByRole('button',{name:'Start from the overview'}).click({timeout:30000});
 for(const path of ['','program','ideas','questions','literature','gaps','experiments','failure-lab','evidence','results','notebook','outputs','publications','software','opportunities','skills','roadmap','timeline','week','today','settings']){
  const response=await page.goto(base+'/'+path);await page.locator('#main-content').waitFor();await page.waitForTimeout(150);const errors=(await page.getByRole('alert').allTextContents()).filter(value=>value.trim());results.push({path:'/'+path,status:response.status(),title:await page.locator('#main-content h1').first().textContent(),alerts:errors});
  if(['','program','evidence'].includes(path)){if(path)await page.locator('.react-flow').waitFor();await page.waitForTimeout(300);await page.screenshot({path:artifact+(path||'dashboard')+'.png',fullPage:true})}
 }
 const external=await browser.newPage({viewport:{width:1440,height:1000}});await external.goto('http://127.0.0.1:3000/login');const response=await external.request.post('http://127.0.0.1:3000/api/auth/login',{headers:{Origin:'http://127.0.0.1:3000'},data:{token:process.env.SCIENCE_TEST_TOKEN??'1234'}});results.push({path:'Rori login',status:response.status()});
 if(response.ok()){await external.goto('http://127.0.0.1:3000/project-overview');await external.getByText('Citizen Scientist Lab',{exact:true}).first().waitFor({timeout:60000});results.push({path:'Rori project card',status:200});await external.goto('http://127.0.0.1:3000/docs/citizen-scientist-lab');await external.getByRole('heading',{name:'Citizen Scientist Lab',exact:true}).first().waitFor({timeout:60000});results.push({path:'Rori documentation',status:200})}
 writeFileSync(artifact+'smoke.json',JSON.stringify({results,pageErrors,consoleErrors},null,2));
 console.log(JSON.stringify({pages:results.length,pageErrors:pageErrors.length,consoleErrors:consoleErrors.length,nonOK:results.filter(r=>r.status!==200)},null,2));
 if(pageErrors.length||consoleErrors.length||results.some(r=>r.status!==200||(r.alerts??[]).length))process.exitCode=1;
}catch(error){console.error(error.message);writeFileSync(artifact+'smoke.json',JSON.stringify({results,pageErrors,consoleErrors,error:error.message},null,2));process.exitCode=1}finally{await browser.close()}
