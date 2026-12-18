// The fixed board every mockup draws. Sample asks, not real sessions.
window.BOARD = {
  stacks: [
    {
      project: "~/workspace/shop",
      session: "invoice-flow",
      source: "shop-42: Pay by invoice",
      blocks: "the invoice endpoint and its tests",
      cards: [
        {
          id: "c1", status: "answered", answer: "Round each line",
          q: "Which rounding should the invoice total use?",
          options: ["Round each line", "Round the total once", "Ask finance first"],
          rec: "Round each line, then add the rounded lines.",
          why: "The printed lines then always add up to the total the customer sees.",
          details: ["How receipts round today"]
        },
        {
          id: "c2", status: "open", focus: true,
          q: "When the invoice email fails, should we retry or flag the order for a person?",
          options: ["Retry 3 times, then flag", "Flag at once", "Retry until it goes through"],
          rec: "Retry 3 times over an hour, then flag the order.",
          why: "Most failures are the mail provider's short outages; a person only sees the ones that stay broken.",
          details: ["What the mailer does today", "Failures last month"]
        },
        {
          id: "c3", status: "open",
          q: "Keep the old /pay endpoint for one more release?",
          options: ["Keep it one release", "Remove it now"],
          rec: "Keep it one release.",
          why: "The mobile app still calls it until its next store update.",
          details: []
        }
      ]
    },
    {
      project: "~/workspace/blog",
      session: "orm-post",
      source: "Draft: Why I stopped using an ORM",
      blocks: "the outline",
      cards: [
        {
          id: "c4", status: "answered", typed: true,
          answer: "Five years of hand-written SQL, and what it cost me",
          q: "Which title should the post use?",
          options: ["Why I stopped using an ORM", "SQL is the API", "The ORM tax"],
          rec: "Why I stopped using an ORM",
          why: "It matches the slug and what readers search for.",
          details: []
        },
        {
          id: "c5", status: "later",
          q: "Include the benchmark chart, or link to the gist?",
          options: ["Include the chart", "Link to the gist"],
          rec: "Link to the gist.",
          why: "The numbers are from one laptop and will date quickly.",
          details: ["The benchmark setup"]
        }
      ]
    }
  ],
  // The keys the focused card takes, letters for answers.
  keys: [
    ["a b c", "pick an answer"],
    ["t", "type an answer"],
    ["l", "park for later"],
    ["d", "details"],
    ["j k", "next, previous card"],
    ["u", "go back"],
    ["s", "send this stack"],
    ["?", "all keys"]
  ]
};
window.LETTERS = "abcdefgh";
window.esc = s => String(s).replace(/[&<>"']/g, c => ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]));
window.answered = st => st.cards.filter(c => c.status === "answered").length;
window.sendLabel = n => n === 1 ? "Send 1 answer" : "Send " + n + " answers";
