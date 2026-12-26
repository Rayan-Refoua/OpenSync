import test from "node:test";
import assert from "node:assert/strict";
import {auditFacts,auditionLevels,matchingPairs,nextPending,reviewEffect,timelinePosition} from "./match-queue.js";

test("review positions use drift knots and do not invent absolute times for disconnected groups",()=>{
  const ref = {duration:100,mapping:[[0,1],[50,51],[100,103]]};
  assert.equal(timelinePosition({shift:75},ref),"≈ 77.000 s");
  ref.state="unresolved";
  assert.equal(timelinePosition({shift:75},ref),"Local group");
  assert.deepEqual(auditFacts({shift:-3},ref,{duration:10})[1],["Overlap","7.00 s"]);
  assert.match(reviewEffect({canAccept:false},ref,{}),/unchanged/);
  assert.match(reviewEffect({canAccept:true},ref,{}),/separate group/);
});

test("filtering separates audit, pending and draft and searches across both filenames",()=>{
  const clips=[{name:"Camera 1"},{name:"Boom"}];
  const rows=["a","b","c"].map(id=>({id,query:1,reference:0,shift:2,auditOnly:id==="c"}));
  const select=(filter,q="")=>matchingPairs(rows,clips,id=>id==="b"?"confirmed":null,filter,q);
  assert.deepEqual(select("pending","boom camera"),[rows[0]]);
  assert.deepEqual(select("done"),[rows[1]]);
  assert.deepEqual(select("audit"),[rows[2]]);
  assert.equal(nextPending(rows,"c",c=>c.id==="a"),rows[0]);
  assert.equal(nextPending(rows,"a",c=>c.id==="a"),undefined);
});

test("audition levels never increase gain or mute a source when the other is silent",()=>{
  const b=x=>({numberOfChannels:1,length:1,getChannelData:()=>[x]});
  assert.deepEqual(auditionLevels([b(1),b(.25)]),[.25,1]);
  assert.deepEqual(auditionLevels([b(0),b(.25)]),[1,1]);
  assert.equal(auditionLevels([b(.001),b(1)])[1],10**(-18/20));
});
