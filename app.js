const $ = (id) => document.getElementById(id);

const top_ = document.querySelector('.top');
const onScroll = () => top_.classList.toggle('solid', scrollY > 24);
addEventListener('scroll', onScroll, { passive: true });
onScroll();

// The lock: each button carries the shortened reply from the real test log.
const attempts = [...document.querySelectorAll('#tries button')];
const show = (button) => {
  for (const b of attempts) b.setAttribute('aria-pressed', b === button);
  button.classList.add('done');
  $('tried').textContent = button.textContent;
  $('said').textContent = button.dataset.r;
  const s = Number(button.dataset.t);
  $('back').textContent = s ? `Confirmed ${s} second${s > 1 ? 's' : ''} later.` : 'It never stopped.';
  const n = attempts.filter((b) => b.classList.contains('done')).length;
  $('count').textContent = n === attempts.length ? 'You tried all 24. All 24 held.' : `You’ve tried ${n} of ${attempts.length}. All ${attempts.length} held.`;
};
for (const b of attempts) b.addEventListener('click', () => show(b));
show(attempts[2]);

// The wait
const when = () => {
  const h = Number(document.querySelector('#hours input:checked').value);
  const at = new Date(Date.now() + h * 36e5);
  $('when').textContent = at.toLocaleString('en-GB', { weekday: 'long', hour: '2-digit', minute: '2-digit' }).replace(/,? at |, /, ' at ');
};
$('hours').addEventListener('change', when);
when();
setInterval(when, 30000);

// Ten minutes, with the same words the app uses (urge_page.dart).
const steps = [
  'Stand up. Take your hands off the keyboard.',
  'Leave this room. Leave your phone behind.',
  'Drink a glass of cold water, slowly.',
  'Splash cold water on your face.',
  'Do twenty push-ups or squats.',
  'Open a window, or step outside.',
  'Message someone. It can be about anything.',
  'Name what you feel: bored, lonely, stressed, tired?',
  'Pick one small thing to do next, and set it up.',
  'You are nearly through. Keep breathing.',
];
const helps = {
  Bored: ['You need something to do, not something to watch. Stand up.', 'Pick the smallest job in the room and finish it.', 'Go for a walk without your phone.'],
  Lonely: ['You want a person, not a picture. Message one now.', 'Call someone, even for two minutes.', 'Go where other people are: a shop, a park, the next room.'],
  Stressed: ['Drop your shoulders. Breathe out longer than you breathe in.', 'Write down the one thing that is worrying you most.', 'Move hard for one minute: stairs, squats, push-ups.'],
  Tired: ['Your body is asking for sleep. Leave the screen here.', 'Brush your teeth and turn the lights down.', 'Lie down in the dark. Nothing else needs you tonight.'],
  Sad: ['It is all right to feel this. You don’t have to numb it.', 'Tell someone the truth about how today went.', 'Put on one song, and only listen.'],
  'Just curious': ['You already know what is there, and how you feel afterwards.', 'Close this browser tab, then the next one.', 'Read your reason again, slowly.'],
};
const chips = [...document.querySelectorAll('.chips button')];
const LENGTH = 600;
const intro = [$('step').textContent, $('urge-text').textContent];
let started = 0, timer = 0, feeling = null, feltAt = 0;

const elapsed = () => Math.min(LENGTH, Math.floor((Date.now() - started) / 1000));
const say = (id, text) => { if ($(id).textContent !== text) $(id).textContent = text; };

function end(passed) {
  clearInterval(timer);
  timer = 0;
  $('breath').classList.remove('on');
  $('feel').hidden = $('stop').hidden = true;
  $('go').textContent = passed ? 'Ten more minutes' : 'Start ten minutes';
  say('step', passed ? 'It passed.' : intro[0]);
  $('urge-text').hidden = false;
  say('urge-text', passed ? 'You didn’t need it. Each one you beat makes the next a little easier to face.' : intro[1]);
  $('urge-night').style.opacity = passed ? 0 : 1;
  say('left', passed ? 'Done' : '10:00');
  say('inout', passed ? 'Well done' : 'Breathe in');
}
function tick() {
  const s = elapsed();
  if (s >= LENGTH) return end(true);
  const minute = Math.floor(s / 60);
  const tips = helps[feeling];
  say('step', tips && minute - feltAt < tips.length ? tips[minute - feltAt] : steps[minute]);
  const left = LENGTH - s;
  say('left', `${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}`);
  say('inout', s % 10 < 4 ? 'Breathe in' : 'Breathe out');
  $('urge-night').style.opacity = 1 - s / LENGTH;
}
$('go').addEventListener('click', () => {
  if (timer) return end(true);
  started = Date.now();
  feeling = null;
  for (const c of chips) c.setAttribute('aria-pressed', false);
  $('feel').hidden = $('stop').hidden = false;
  $('urge-text').hidden = true;
  $('go').textContent = 'It passed';
  $('breath').classList.add('on');
  timer = setInterval(tick, 250);
  tick();
});
$('stop').addEventListener('click', () => { end(false); $('go').focus(); });
for (const chip of chips) chip.addEventListener('click', () => {
  feeling = chip.textContent;
  feltAt = Math.floor(elapsed() / 60);
  for (const c of chips) c.setAttribute('aria-pressed', c === chip);
  tick();
});
