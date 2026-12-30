module Threads.TitleOnceTest exposing (suite)

{-| A bead's title, written in brackets after its id, is shown once in a card:
where the same id with the same words stands above, the page leaves the bracket
out.
-}

import Connection.Requests as Requests
import Expect
import Fixtures exposing (emptyDetail)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.RichText as RichText exposing (Align(..), Block(..), Inline(..), LinkKind(..))
import Main
import Page.BeadTitles as BeadTitles
import Page.Page as Page
import State.Snapshot as Snapshot exposing (Status(..))
import State.Snapshot.Bead exposing (Bead)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, id, tag, text)
import Test.Runner
import TestPage exposing (apply, update, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Threads.Threads as Threads


suite : Test
suite =
    describe "a bead's title is shown once in a card"
        [ reportCard
        , hover
        , sameIdSameWords
        , mentionForms
        , standsAbove
        , heading
        , sameLookingOptions
        , linkedBracket
        , briefingSplit
        , markedUp
        , keptWhole
        , suggestedMark
        , sentWhole
        , openingParts
        , ownersWords
        , otherStates
        , savedReport
        ]


reportCard : Test
reportCard =
    test "the card of report r53 says the title once, in the source's heading" <|
        \_ ->
            cardsPage
                [ card "c2"
                    |> from "bs-6vj5"
                    |> briefed [ para "bs-6vj5 (Tell me a paused run waits on other work, not on me) is built and reviewed." ]
                    |> asks "Land bs-6vj5 (Tell me a paused run waits on other work, not on me) on bjornstack's main?"
                    |> follows "c1" "Story A: file and build \"Tell me a paused run waits on other work, not on me\"?" ""
                ]
                |> apply [ titled "bs-6vj5" "Tell me a paused run waits on other work, not on me" ]
                |> Expect.all
                    [ sourceName >> reads "bs-6vj5: Tell me a paused run waits on other work, not on me"
                    , firstLine >> reads "bs-6vj5 is built and reviewed."
                    , partOfCard "c2" "follows-question" >> reads "Story A: file and build \"Tell me a paused run waits on other work, not on me\"?"
                    , question "c2" >> reads "Land bs-6vj5 on bjornstack's main?"
                    ]


hover : Test
hover =
    test "an id without its title still leads to it: pointing at the second dk-1 shows the title" <|
        \_ ->
            let
                opened : Page.Model
                opened =
                    cardsPage [ card "c1" |> asks "Is dk-1 (Fix the fonts) done, and dk-1 (Fix the fonts) tested?" ]

                pointed : Result String Page.Msg
                pointed =
                    opened
                        |> question "c1"
                        |> Query.findAll [ dataPart "bead-link" ]
                        |> Query.index 1
                        |> Event.simulate mouseenter
                        |> Event.toResult
            in
            case pointed of
                Ok msg ->
                    opened
                        |> Expect.all
                            [ question "c1" >> reads "Is dk-1 (Fix the fonts) done, and dk-1 tested?"
                            , apply [ msg, titled "dk-1" "Fix the fonts" ]
                                >> viewing
                                >> Query.find [ dataPiece "bead-title" ]
                                >> reads "Fix the fonts"
                            ]

                Err error ->
                    Expect.fail error


sameIdSameWords : Test
sameIdSameWords =
    describe "only the same id with the same words is a repeat"
        (List.map questionReads
            [ { name = "the same id and words lose the second bracket", question = "Is dk-1 (Fix the fonts) fixed by dk-1 (Fix the fonts)?", want = "Is dk-1 (Fix the fonts) fixed by dk-1?" }
            , { name = "one letter less is another title", question = "Is dk-1 (Fix the fonts) fixed by dk-1 (Fix the font)?", want = "Is dk-1 (Fix the fonts) fixed by dk-1 (Fix the font)?" }
            , { name = "another case is another title", question = "Is dk-1 (Fix the fonts) fixed by dk-1 (fix the fonts)?", want = "Is dk-1 (Fix the fonts) fixed by dk-1 (fix the fonts)?" }
            , { name = "more words in the bracket are another title", question = "Is dk-1 (Fix the fonts) fixed by dk-1 (3bbc9965, Fix the fonts)?", want = "Is dk-1 (Fix the fonts) fixed by dk-1 (3bbc9965, Fix the fonts)?" }
            , { name = "another id keeps its title", question = "Is dk-1 (Fix the fonts) fixed by dk-2 (Fix the fonts)?", want = "Is dk-1 (Fix the fonts) fixed by dk-2 (Fix the fonts)?" }
            , { name = "a title after a colon is no mention", question = "Is dk-1: Fix the fonts fixed by dk-1 (Fix the fonts)?", want = "Is dk-1: Fix the fonts fixed by dk-1 (Fix the fonts)?" }
            , { name = "an id of an unknown prefix keeps every bracket", question = "Is zz-1 (Fix the fonts) fixed by zz-1 (Fix the fonts)?", want = "Is zz-1 (Fix the fonts) fixed by zz-1 (Fix the fonts)?" }
            , { name = "a title that holds brackets is read whole", question = "Is dk-3 (Show times (UTC) on Work) fixed by dk-3 (Show times (UTC) on Work)?", want = "Is dk-3 (Show times (UTC) on Work) fixed by dk-3?" }
            , { name = "a part of a title that holds brackets is another title", question = "Is dk-3 (Show times (UTC) on Work) fixed by dk-3 (Show times)?", want = "Is dk-3 (Show times (UTC) on Work) fixed by dk-3 (Show times)?" }
            , { name = "a title with one bracket without its pair is repeated", question = "Is dk-4 (Fix the ) key) fixed by dk-4 (Fix the ) key)?", want = "Is dk-4 (Fix the ) key) fixed by dk-4 (Fix the ) key)?" }
            ]
        )


mentionForms : Test
mentionForms =
    describe "what counts as a mention within one question"
        (List.map questionReads
            [ { name = "the white space before the bracket goes with it", question = "dk-1 (Fix the fonts) is old; dk-1 (Fix the fonts), which is late", want = "dk-1 (Fix the fonts) is old; dk-1, which is late" }
            , { name = "nothing between the id and the bracket", question = "dk-1 (Fix the fonts) and dk-1(Fix the fonts).", want = "dk-1 (Fix the fonts) and dk-1." }
            , { name = "the bracket on the next line", question = "dk-1 (Fix the fonts) and dk-1\n(Fix the fonts).", want = "dk-1 (Fix the fonts) and dk-1." }
            , { name = "white space of any length before the bracket", question = "dk-1 (Fix the fonts) and dk-1   \n\t  (Fix the fonts).", want = "dk-1 (Fix the fonts) and dk-1." }
            , { name = "white space of any length in the title counts as one space", question = "dk-1 (Fix the fonts) and dk-1 (Fix   the\nfonts).", want = "dk-1 (Fix the fonts) and dk-1." }
            , { name = "words between the id and the bracket make no mention", question = "dk-1 (Fix the fonts) and dk-1 now (Fix the fonts).", want = "dk-1 (Fix the fonts) and dk-1 now (Fix the fonts)." }
            , { name = "an empty bracket stays", question = "Is dk-1 () fixed by dk-1 ()?", want = "Is dk-1 () fixed by dk-1 ()?" }
            , { name = "a closing bracket without its pair keeps every bracket", question = "dk-1 (Fix the fonts) and dk-1 (Fix the fonts) :)", want = "dk-1 (Fix the fonts) and dk-1 (Fix the fonts) :)" }
            , { name = "an opening bracket without its pair keeps every bracket", question = ":( dk-1 (Fix the fonts) and dk-1 (Fix the fonts)", want = ":( dk-1 (Fix the fonts) and dk-1 (Fix the fonts)" }
            , { name = "two different brackets for an id both stay when they come again", question = "dk-1 (A), dk-1 (B), dk-1 (A), dk-1 (B)", want = "dk-1 (A), dk-1 (B), dk-1 (A), dk-1 (B)" }
            , { name = "two different brackets for one id leave another id's repeat short", question = "dk-1 (A), dk-1 (B), dk-2 (C), dk-1 (A) and dk-2 (C)", want = "dk-1 (A), dk-1 (B), dk-2 (C), dk-1 (A) and dk-2" }
            , { name = "a bracket of 500 characters is a title", question = "dk-1 (" ++ longest ++ ") and dk-1 (" ++ longest ++ ")", want = "dk-1 (" ++ longest ++ ") and dk-1" }
            , { name = "a bracket of 501 characters is no title", question = "dk-1 (" ++ tooLong ++ ") and dk-1 (" ++ tooLong ++ ")", want = "dk-1 (" ++ tooLong ++ ") and dk-1 (" ++ tooLong ++ ")" }
            , { name = "a bracket too long for a title is no second bracket", question = "dk-1 (A), dk-1 (" ++ tooLong ++ "), dk-1 (A)", want = "dk-1 (A), dk-1 (" ++ tooLong ++ "), dk-1" }
            , { name = "a repeated bracket with a letter right after it stays", question = "dk-1 (A) and dk-1 (A)bis", want = "dk-1 (A) and dk-1 (A)bis" }
            , { name = "a repeated bracket with a digit right after it stays", question = "dk-1 (A) and dk-1 (A)2", want = "dk-1 (A) and dk-1 (A)2" }
            , { name = "a repeated bracket with a hyphen right after it stays", question = "dk-1 (A) and dk-1 (A)-2", want = "dk-1 (A) and dk-1 (A)-2" }
            , { name = "a repeated bracket with a full stop and a digit right after it stays", question = "dk-1 (A) and dk-1 (A).2", want = "dk-1 (A) and dk-1 (A).2" }
            , { name = "a repeated bracket with a full stop and a letter right after it is cut", question = "dk-1 (A) and dk-1 (A).Then", want = "dk-1 (A) and dk-1.Then" }
            , { name = "a repeated bracket with /notes.md right after it stays", question = "dk-1 (A) and dk-1 (A)/notes.md", want = "dk-1 (A) and dk-1 (A)/notes.md" }
            , { name = "a repeated bracket with .md/a.b right after it stays", question = "dk-1 (A) and dk-1 (A).md/a.b", want = "dk-1 (A) and dk-1 (A).md/a.b" }
            , { name = "a repeated bracket with a closing bracket right after it is cut", question = "dk-1 (A) (see dk-1 (A))", want = "dk-1 (A) (see dk-1)" }
            , { name = "a bracket that stays for what follows it keeps every bracket of its text", question = "dk-1 (A).2 and dk-1 (A).2 and dk-1 (A)", want = "dk-1 (A).2 and dk-1 (A).2 and dk-1 (A)" }
            , { name = "a folder before the id that would make a path without the bracket keeps the text whole", question = "dk-1 (A) and docs/dk-1 (A).md", want = "dk-1 (A) and docs/dk-1 (A).md" }
            , { name = "a folder under the project before the id keeps the text whole", question = "dk-1 (A) and /work/p/docs/dk-1 (A).md", want = "dk-1 (A) and /work/p/docs/dk-1 (A).md" }
            , { name = "a folder and a file name that runs into the id keep the text whole", question = "dk-1 (A) and docs/x_dk-1 (A).md", want = "dk-1 (A) and docs/x_dk-1 (A).md" }
            , { name = "ids and paths inside a title that is cut do not keep it", question = "dk-1 (Fix dk-2 in web/a.go) and dk-1 (Fix dk-2 in web/a.go)", want = "dk-1 (Fix dk-2 in web/a.go) and dk-1" }
            , { name = "a character outside the basic plane before the ids does not move the cut", question = "🎉 dk-1 (Fix the fonts) and dk-1 (Fix the fonts) now", want = "🎉 dk-1 (Fix the fonts) and dk-1 now" }
            , { name = "a file path before the ids does not move the cut", question = "In web/a.go, dk-1 (Fix the fonts) and dk-1 (Fix the fonts) now", want = "In web/a.go, dk-1 (Fix the fonts) and dk-1 now" }
            ]
        )


longest : String
longest =
    String.repeat 500 "x"


tooLong : String
tooLong =
    String.repeat 501 "x"


questionReads : { name : String, question : String, want : String } -> Test
questionReads row =
    test row.name <|
        \_ ->
            cardsPage [ card "c1" |> asks row.question ]
                |> question "c1"
                |> reads row.want


standsAbove : Test
standsAbove =
    describe "what stands above"
        (List.map partReads
            [ { name = "the first line of the briefing counts for the question"
              , cards = [ card "c1" |> briefed [ para "dk-1 (Fix the fonts) is built." ] |> asks "Land dk-1 (Fix the fonts)?" ]
              , open = []
              , find = question "c1"
              , want = "Land dk-1?"
              }
            , { name = "the first line of the briefing counts for the question of the source's second card"
              , cards =
                    [ card "c1" |> briefed [ para "dk-1 (Fix the fonts) is built." ]
                    , card "c2" |> asks "Land dk-1 (Fix the fonts)?"
                    ]
              , open = []
              , find = question "c2"
              , want = "Land dk-1?"
              }
            , { name = "the first line of the briefing counts for the question of the follow-up, which has no source line of its own"
              , cards = aroundFollowUp
              , open = []
              , find = question "c3"
              , want = "Land dk-1?"
              }
            , { name = "the first line of the briefing counts for the question of the thread after that follow-up, which has no source line of its own"
              , cards = aroundFollowUp
              , open = []
              , find = question "c2"
              , want = "Land dk-1?"
              }
            , { name = "two different brackets in the first line of the briefing keep one of them whole in the question of the source's second card"
              , cards =
                    [ card "c1" |> briefed [ para "dk-1 (A) or dk-1 (B) is built." ]
                    , card "c2" |> asks "Is dk-1 (A) done, and dk-1 (A) tested?"
                    ]
              , open = []
              , find = question "c2"
              , want = "Is dk-1 (A) done, and dk-1 (A) tested?"
              }
            , { name = "the first line of another source's briefing does not count"
              , cards =
                    [ card "c1" |> briefed [ para "dk-1 (Fix the fonts) is built." ]
                    , card "c2" |> from "other" |> asks "Land dk-1 (Fix the fonts)?"
                    ]
              , open = []
              , find = question "c2"
              , want = "Land dk-1 (Fix the fonts)?"
              }
            , { name = "the first line of the briefing counts for its folded rest"
              , cards = [ card "c1" |> briefed [ para "dk-1 (Fix the fonts) is built.", para "dk-1 (Fix the fonts) passed." ] ]
              , open = []
              , find = rest
              , want = "dk-1 passed."
              }
            , { name = "the folded rest does not count for the question"
              , cards = [ card "c1" |> briefed [ para "Built.", para "dk-1 (Fix the fonts) passed." ] |> asks "Land dk-1 (Fix the fonts)?" ]
              , open = []
              , find = question "c1"
              , want = "Land dk-1 (Fix the fonts)?"
              }
            , { name = "the folded rest counts further down in itself"
              , cards = [ card "c1" |> briefed [ para "Built.", para "dk-1 (Fix the fonts) passed.", para "Then dk-1 (Fix the fonts) merged." ] ]
              , open = []
              , find = rest
              , want = "dk-1 (Fix the fonts) passed.Then dk-1 merged."
              }
            , { name = "the question of the card above does not count"
              , cards = [ card "c1" |> asks "Land dk-1 (Fix the fonts)?", card "c2" |> asks "Ship dk-1 (Fix the fonts)?" ]
              , open = []
              , find = question "c2"
              , want = "Ship dk-1 (Fix the fonts)?"
              }
            , { name = "the quoted earlier question counts for the question"
              , cards = [ card "c1" |> follows "" "Is dk-1 (Fix the fonts) done?" "" |> asks "Land dk-1 (Fix the fonts)?" ]
              , open = []
              , find = question "c1"
              , want = "Land dk-1?"
              }
            , { name = "the earlier answer in the quote does not count"
              , cards = [ card "c1" |> follows "" "Which?" "dk-1 (Fix the fonts)" |> asks "Land dk-1 (Fix the fonts)?" ]
              , open = []
              , find = question "c1"
              , want = "Land dk-1 (Fix the fonts)?"
              }
            , { name = "the question counts for the suggestion"
              , cards = [ card "c1" |> asks "Land dk-1 (Fix the fonts)?" |> suggests "Land dk-1 (Fix the fonts)" ]
              , open = []
              , find = partOfCard "c1" "suggestion"
              , want = "Suggested: Land dk-1"
              }
            , { name = "the suggestion counts for the why"
              , cards = [ card "c1" |> suggests "dk-1 (Fix the fonts)" |> explains [ para "dk-1 (Fix the fonts) is done." ] ]
              , open = []
              , find = partOfCard "c1" "suggestion"
              , want = "Suggested: dk-1 (Fix the fonts) dk-1 is done."
              }
            , { name = "the why counts for an option"
              , cards = [ card "c1" |> explains [ para "dk-1 (Fix the fonts) is done." ] |> offers [ "Neither", "Land dk-1 (Fix the fonts)" ] ]
              , open = []
              , find = option "c1" 1
              , want = "Land dk-1"
              }
            , { name = "an option counts for the title of a detail"
              , cards = [ card "c1" |> offers [ "Land dk-1 (Fix the fonts)" ] |> detailed [ detail "dk-1 (Fix the fonts) today" [ para "x" ] ] ]
              , open = []
              , find = detailTitle "c1" 0
              , want = "dk-1 today"
              }
            , { name = "the title of a detail counts for its body"
              , cards = [ card "c1" |> detailed [ detail "dk-1 (Fix the fonts)" [ para "dk-1 (Fix the fonts) is done." ] ] ]
              , open = []
              , find = detailBody "c1" 0
              , want = "dk-1 is done."
              }
            , { name = "the body of a detail counts for its later paragraph"
              , cards = [ card "c1" |> detailed [ detail "Today" [ para "dk-1 (Fix the fonts).", para "Then dk-1 (Fix the fonts)." ] ] ]
              , open = []
              , find = detailBody "c1" 0
              , want = "dk-1 (Fix the fonts).Then dk-1."
              }
            , { name = "the body of a detail does not count for the title of the next"
              , cards = [ card "c1" |> detailed [ detail "Today" [ para "dk-1 (Fix the fonts)." ], detail "dk-1 (Fix the fonts) next" [ para "x" ] ] ]
              , open = []
              , find = detailTitle "c1" 1
              , want = "dk-1 (Fix the fonts) next"
              }
            , { name = "the body of a detail does not count for the body of the next"
              , cards = [ card "c1" |> detailed [ detail "Today" [ para "dk-1 (Fix the fonts)." ], detail "Later" [ para "dk-1 (Fix the fonts) again." ] ] ]
              , open = []
              , find = detailBody "c1" 1
              , want = "dk-1 (Fix the fonts) again."
              }
            , { name = "the question counts for the body of a detail"
              , cards = [ card "c1" |> asks "Land dk-1 (Fix the fonts)?" |> detailed [ detail "Today" [ para "dk-1 (Fix the fonts) is done." ] ] ]
              , open = []
              , find = detailBody "c1" 0
              , want = "dk-1 is done."
              }
            , { name = "the question counts for the body of a detail in an option's opened box"
              , cards = [ card "c1" |> asks "Land dk-1 (Fix the fonts)?" |> offers [ "Do it" ] |> detailed [ optionDetail "Do it" "Cost" [ para "dk-1 (Fix the fonts) is small." ] ] ]
              , open = [ Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "Do it") ]
              , find = optionBox "c1" >> Query.find [ dataPart "rich-text" ]
              , want = "dk-1 is small."
              }
            , { name = "an option's opened box does not count for the title of a detail below it"
              , cards =
                    [ card "c1"
                        |> offers [ "Do it" ]
                        |> detailed [ optionDetail "Do it" "Cost" [ para "dk-1 (Fix the fonts) is small." ], detail "dk-1 (Fix the fonts) today" [ para "x" ] ]
                    ]
              , open = [ Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "Do it") ]
              , find = detailTitle "c1" 1
              , want = "dk-1 (Fix the fonts) today"
              }
            , { name = "a later title of a detail does not count for the body of an earlier one"
              , cards = [ card "c1" |> detailed [ detail "Today" [ para "dk-1 (Fix the fonts)." ], detail "dk-1 (Fix the fonts) next" [ para "x" ] ] ]
              , open = []
              , find = detailBody "c1" 0
              , want = "dk-1 (Fix the fonts)."
              }
            , { name = "the title of a detail below does not count for an option's opened box"
              , cards =
                    [ card "c1"
                        |> offers [ "Do it" ]
                        |> detailed [ optionDetail "Do it" "Cost" [ para "dk-1 (Fix the fonts) is small." ], detail "dk-1 (Fix the fonts) today" [ para "x" ] ]
                    ]
              , open = [ Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "Do it") ]
              , find = optionBox "c1" >> Query.find [ dataPart "rich-text" ]
              , want = "dk-1 (Fix the fonts) is small."
              }
            , { name = "the question counts for the title of a detail in an option's opened box"
              , cards = [ card "c1" |> asks "Land dk-1 (Fix the fonts)?" |> offers [ "Do it" ] |> detailed [ optionDetail "Do it" "dk-1 (Fix the fonts) cost" [ para "x" ] ] ]
              , open = [ Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "Do it") ]
              , find = optionBox "c1" >> Query.find [ class "detail-title" ]
              , want = "dk-1 cost"
              }
            , { name = "the first line of the briefing counts for the opened earlier card"
              , cards = [ card "c1" |> briefed [ para "dk-1 (Fix the fonts) is built." ] |> follows "c0" "Which?" "" ]
              , open = earlierOpened (earlier |> briefed [ para "dk-1 (Fix the fonts) was planned." ])
              , find = partOfCard "c1" "follows-briefing"
              , want = "dk-1 was planned."
              }
            , { name = "the first line of the briefing counts for the question the opened earlier card quotes itself"
              , cards = [ underBriefing ]
              , open = earlierOpened (earlier |> follows "c00" "Is dk-1 (Fix the fonts) done?" "")
              , find = partOfCard "c1" "follows-earlier"
              , want = "Is dk-1 done?"
              }
            , { name = "the first line of the briefing counts for an option of the opened earlier card"
              , cards = [ underBriefing ]
              , open = earlierOpened (earlier |> offers [ "Land dk-1 (Fix the fonts)" ])
              , find = partOfCard "c1" "follows-option"
              , want = "Land dk-1"
              }
            , { name = "the first line of the briefing counts for the title of an option's detail in the opened earlier card"
              , cards = [ underBriefing ]
              , open = earlierOpened (earlier |> offers [ "Do it" ] |> detailed [ optionDetail "Do it" "dk-1 (Fix the fonts) cost" [ para "x" ] ])
              , find = partOfCard "c1" "follows-option" >> Query.find [ class "detail-title" ]
              , want = "dk-1 cost"
              }
            , { name = "the first line of the briefing counts for the body of an option's detail in the opened earlier card"
              , cards = [ underBriefing ]
              , open = earlierOpened (earlier |> offers [ "Do it" ] |> detailed [ optionDetail "Do it" "Cost" [ para "dk-1 (Fix the fonts) is small." ] ])
              , find = partOfCard "c1" "follows-option" >> Query.find [ dataPart "rich-text" ]
              , want = "dk-1 is small."
              }
            , { name = "an option's detail in the opened earlier card counts for the next option"
              , cards = [ card "c1" |> follows "c0" "Which?" "" ]
              , open = earlierOpened (earlier |> offers [ "Do it", "Land dk-1 (Fix the fonts)" ] |> detailed [ optionDetail "Do it" "Cost" [ para "dk-1 (Fix the fonts) is small." ] ])
              , find = viewing >> Query.find [ id "card-c1" ] >> Query.findAll [ dataPart "follows-option" ] >> Query.index 1
              , want = "Land dk-1"
              }
            , { name = "the first line of the briefing counts for the suggestion of the opened earlier card"
              , cards = [ underBriefing ]
              , open = earlierOpened (earlier |> suggests "Land dk-1 (Fix the fonts)")
              , find = partOfCard "c1" "follows-suggestion"
              , want = "Suggested: Land dk-1"
              }
            , { name = "the first line of the briefing counts for the title of a detail of the opened earlier card"
              , cards = [ underBriefing ]
              , open = earlierOpened (earlier |> detailed [ detail "dk-1 (Fix the fonts) today" [ para "x" ] ])
              , find = partOfCard "c1" "follows-detail" >> Query.find [ class "detail-title" ]
              , want = "dk-1 today"
              }
            , { name = "the first line of the briefing counts for the body of a detail of the opened earlier card"
              , cards = [ underBriefing ]
              , open = earlierOpened (earlier |> detailed [ detail "Today" [ para "dk-1 (Fix the fonts) is done." ] ])
              , find = partOfCard "c1" "follows-detail" >> Query.find [ dataPart "rich-text" ]
              , want = "dk-1 is done."
              }
            , { name = "the quoted question counts for the briefing of the opened earlier card"
              , cards = [ card "c1" |> follows "c0" "Is dk-1 (Fix the fonts) done?" "" ]
              , open = earlierOpened (earlier |> briefed [ para "dk-1 (Fix the fonts) was planned." ])
              , find = partOfCard "c1" "follows-briefing"
              , want = "dk-1 was planned."
              }
            , { name = "the question the opened earlier card quotes itself counts for its briefing"
              , cards = [ card "c1" |> follows "c0" "Which?" "" ]
              , open = earlierOpened (earlier |> follows "c00" "Is dk-1 (Fix the fonts) done?" "" |> briefed [ para "dk-1 (Fix the fonts) was planned." ])
              , find = partOfCard "c1" "follows-briefing"
              , want = "dk-1 was planned."
              }
            , { name = "the briefing of the opened earlier card counts for its why"
              , cards = [ card "c1" |> follows "c0" "Which?" "" ]
              , open = earlierOpened (earlier |> briefed [ para "dk-1 (Fix the fonts) was planned." ] |> suggests "Keep it" |> explains [ para "dk-1 (Fix the fonts) held." ])
              , find = partOfCard "c1" "follows-suggestion"
              , want = "Suggested: Keep it dk-1 held."
              }
            , { name = "the briefing of the opened earlier card does not count for the question under the quote"
              , cards = [ card "c1" |> follows "c0" "Which?" "" |> asks "Land dk-1 (Fix the fonts)?" ]
              , open = earlierOpened (earlier |> briefed [ para "dk-1 (Fix the fonts) was planned." ])
              , find = question "c1"
              , want = "Land dk-1 (Fix the fonts)?"
              }
            , { name = "the heading of an option's opened box loses the title the option has"
              , cards = [ card "c1" |> offers [ "dk-1 (Fix the fonts)" ] ]
              , open = [ Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "dk-1 (Fix the fonts)") ]
              , find = optionBox "c1" >> Query.find [ tag "h3" ]
              , want = "dk-1"
              }
            , { name = "a suggestion with a bracket left out in its middle reads as one line"
              , cards = [ card "c1" |> suggests "Land dk-1 (Fix the fonts) once dk-1 (Fix the fonts) passes" ]
              , open = []
              , find = partOfCard "c1" "suggestion"
              , want = "Suggested: Land dk-1 (Fix the fonts) once dk-1 passes"
              }
            , { name = "a detail in an option's opened box counts for the title of the next one there"
              , cards =
                    [ card "c1"
                        |> offers [ "Do it" ]
                        |> detailed [ optionDetail "Do it" "Cost" [ para "dk-1 (Fix the fonts) is small." ], optionDetail "Do it" "dk-1 (Fix the fonts) risk" [ para "x" ] ]
                    ]
              , open = [ Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "Do it") ]
              , find = optionBox "c1" >> Query.findAll [ class "detail-title" ] >> Query.index 1
              , want = "dk-1 risk"
              }
            , { name = "the suggestion of the opened earlier card counts for its why"
              , cards = [ card "c1" |> follows "c0" "Which?" "" ]
              , open = earlierOpened (earlier |> suggests "Land dk-1 (Fix the fonts)" |> explains [ para "dk-1 (Fix the fonts) is done." ])
              , find = partOfCard "c1" "follows-suggestion"
              , want = "Suggested: Land dk-1 (Fix the fonts) dk-1 is done."
              }
            , { name = "the why of the opened earlier card counts for its details"
              , cards = [ card "c1" |> follows "c0" "Which?" "" ]
              , open = earlierOpened (earlier |> explains [ para "dk-1 (Fix the fonts) held." ] |> detailed [ detail "dk-1 (Fix the fonts) today" [ para "x" ] ])
              , find = partOfCard "c1" "follows-detail" >> Query.find [ class "detail-title" ]
              , want = "dk-1 today"
              }
            ]
        )


underBriefing : Snapshot.Card
underBriefing =
    card "c1" |> briefed [ para "dk-1 (Fix the fonts) is built." ] |> follows "c0" "Which?" ""


{-| A source's thread c1 with the briefing, its follow-up c3 and another thread
c2, which the page draws in that order with one source line.
-}
aroundFollowUp : List Snapshot.Card
aroundFollowUp =
    [ card "c1" |> from "build" |> briefed [ para "dk-1 (Fix the fonts) is built." ]
    , card "c2" |> from "build" |> briefed [ para "dk-1 (Fix the fonts) is built." ] |> asks "Land dk-1 (Fix the fonts)?"
    , card "c3" |> from "build" |> briefed [ para "dk-1 (Fix the fonts) is built." ] |> follows "c1" "Which?" "" |> asks "Land dk-1 (Fix the fonts)?"
    ]


partReads :
    { name : String
    , cards : List Snapshot.Card
    , open : List Page.Msg
    , find : Page.Model -> Query.Single Page.Msg
    , want : String
    }
    -> Test
partReads row =
    test row.name <|
        \_ ->
            cardsPage row.cards
                |> apply row.open
                |> row.find
                |> reads row.want


heading : Test
heading =
    describe "the source's heading"
        [ test "a title docket cannot read leaves the heading out of what stands above" <|
            \_ ->
                builtFromDk1
                    |> apply [ Page.BeadTitlesMsg (BeadTitles.BeadTitled "dk-1" (Err "dk-1 was not found")) ]
                    |> Expect.all
                        [ sourceName >> reads "dk-1"
                        , firstLine >> reads "dk-1 (Fix the fonts) is built."
                        , question "c1" >> reads "Land dk-1?"
                        ]
        , test "while the title is on its way the heading does not count" <|
            \_ ->
                builtFromDk1
                    |> firstLine
                    |> reads "dk-1 (Fix the fonts) is built."
        , test "once the title is shown the heading counts for the first line, the rest and the question, with no reload" <|
            \_ ->
                builtFromDk1
                    |> apply [ titled "dk-1" "Fix the fonts" ]
                    |> Expect.all
                        [ sourceName >> reads "dk-1: Fix the fonts"
                        , firstLine >> reads "dk-1 is built."
                        , rest >> reads "dk-1 passed."
                        , question "c1" >> reads "Land dk-1?"
                        ]
        , test "the heading alone counts for the questions of both cards of its source, once its title arrives" <|
            \_ ->
                cardsPage
                    [ card "c1" |> from "dk-1" |> briefed [ para "Built." ] |> asks "Land dk-1 (Fix the fonts)?"
                    , card "c2" |> from "dk-1" |> asks "Ship dk-1 (Fix the fonts)?"
                    ]
                    |> Expect.all
                        [ question "c1" >> reads "Land dk-1 (Fix the fonts)?"
                        , apply [ titled "dk-1" "Fix the fonts" ] >> question "c1" >> reads "Land dk-1?"
                        , apply [ titled "dk-1" "Fix the fonts" ] >> question "c2" >> reads "Ship dk-1?"
                        ]
        , describe "the heading counts for the question when the briefing gives no first line to read"
            (List.map headingCountsUnder
                [ { name = "a briefing that starts with a markdown quote", briefing = [ Quote [ para "Built." ] ] }
                , { name = "a briefing that is only a table"
                  , briefing = [ Table { align = [ AlignNone ], head = [ [ Text "State" ] ], rows = [ [ [ Text "Built" ] ] ] } ]
                  }
                ]
            )
        , test "a title in the source's own name counts for the first line, and the heading stays as written" <|
            \_ ->
                cardsPage [ card "c1" |> from "Review of dk-1 (Fix the fonts), round 2" |> briefed [ para "dk-1 (Fix the fonts) is built" ] ]
                    |> Expect.all
                        [ sourceName >> reads "Review of dk-1 (Fix the fonts), round 2"
                        , firstLine >> reads "dk-1 is built"
                        ]
        , test "a title in the source's own name counts for the question" <|
            \_ ->
                cardsPage [ card "c1" |> from "dk-1 (Fix the fonts)" |> briefed [ para "Built." ] |> asks "Land dk-1 (Fix the fonts)?" ]
                    |> question "c1"
                    |> reads "Land dk-1?"
        , test "the heading's title is one of two different brackets, so both stay" <|
            \_ ->
                cardsPage
                    [ card "c1"
                        |> from "dk-1"
                        |> asks "Land dk-1 (built)?"
                        |> suggests "Go"
                        |> explains [ para "dk-1 (Fix the fonts) and dk-1 (built)" ]
                    ]
                    |> apply [ titled "dk-1" "Fix the fonts" ]
                    |> partOfCard "c1" "suggestion"
                    |> reads "Suggested: Go dk-1 (Fix the fonts) and dk-1 (built)"
        , test "a mention inside the title the heading shows counts" <|
            \_ ->
                cardsPage [ card "c1" |> from "dk-1" |> asks "Is dk-2 (Add a key) done?" ]
                    |> apply [ titled "dk-1" "Undo dk-2 (Add a key)" ]
                    |> question "c1"
                    |> reads "Is dk-2 done?"
        , test "a source's name whose brackets do not pair up counts for nothing" <|
            \_ ->
                cardsPage [ card "c1" |> from "dk-1 (Fix the fonts) :)" |> asks "Land dk-1 (Fix the fonts)?" ]
                    |> question "c1"
                    |> reads "Land dk-1 (Fix the fonts)?"
        , test "a heading title with two spaces is the same title as with one" <|
            \_ ->
                cardsPage [ card "c1" |> from "dk-1" |> asks "Land dk-1 (Fix the fonts)?" ]
                    |> apply [ titled "dk-1" "Fix  the fonts" ]
                    |> question "c1"
                    |> reads "Land dk-1?"
        , test "the id in the heading of an option's opened box is plain text" <|
            \_ ->
                cardsPage [ card "c1" |> offers [ "dk-1 (Fix the fonts)" ] ]
                    |> apply [ Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "dk-1 (Fix the fonts)") ]
                    |> optionBox "c1"
                    |> Query.find [ tag "h3" ]
                    |> Query.hasNot [ dataPart "bead-link" ]
        , test "the quoted earlier question is shortened and its id stays plain text" <|
            \_ ->
                cardsPage [ card "c1" |> briefed [ para "dk-1 (Fix the fonts) is built." ] |> follows "c0" "Is dk-1 (Fix the fonts) done?" "" ]
                    |> partOfCard "c1" "follows-question"
                    |> Expect.all
                        [ reads "Is dk-1 done?"
                        , Query.hasNot [ dataPart "bead-link" ]
                        ]
        ]


headingCountsUnder : { name : String, briefing : RichText.Doc } -> Test
headingCountsUnder row =
    test row.name <|
        \_ ->
            cardsPage [ card "c1" |> from "dk-1" |> briefed row.briefing |> asks "Land dk-1 (Fix the fonts)?" ]
                |> apply [ titled "dk-1" "Fix the fonts" ]
                |> question "c1"
                |> reads "Land dk-1?"


builtFromDk1 : Page.Model
builtFromDk1 =
    cardsPage
        [ card "c1"
            |> from "dk-1"
            |> briefed [ para "dk-1 (Fix the fonts) is built.", para "dk-1 (Fix the fonts) passed." ]
            |> asks "Land dk-1 (Fix the fonts)?"
        ]


sameLookingOptions : Test
sameLookingOptions =
    describe "a card's suggestion, options and detail titles are shown as written unless every place among them that names an id has the same bracket"
        (List.map placesRead
            [ { name = "options that differ only in the bracket are whole, as are the question and the suggestion"
              , cards =
                    [ card "c1"
                        |> asks "Ship dk-1 (keep the old data) or dk-1 (delete the old data)?"
                        |> suggests "dk-1 (keep the old data)"
                        |> offers [ "dk-1 (keep the old data)", "dk-1 (delete the old data)" ]
                    ]
              , open = []
              , want =
                    [ ( question "c1", "Ship dk-1 (keep the old data) or dk-1 (delete the old data)?" )
                    , ( partOfCard "c1" "suggestion", "Suggested: dk-1 (keep the old data)" )
                    , ( option "c1" 0, "dk-1 (keep the old data) (suggested)" )
                    , ( option "c1" 1, "dk-1 (delete the old data)" )
                    , ( boxHeading "dk-1 (keep the old data)", "dk-1 (keep the old data)" )
                    , ( boxHeading "dk-1 (delete the old data)", "dk-1 (delete the old data)" )
                    ]
              }
            , { name = "an option that names the id bare keeps every option whole, with its white space, in buttons and box headings"
              , cards =
                    [ card "c1"
                        |> asks "Land dk-1 (with the migration)?"
                        |> offers [ "Land dk-1", "Land dk-1 (with the migration)", "Wait for dk-1  (with the migration)" ]
                    ]
              , open = []
              , want =
                    [ ( option "c1" 0, "Land dk-1 (suggested)" )
                    , ( option "c1" 1, "Land dk-1 (with the migration)" )
                    , ( option "c1" 2, "Wait for dk-1  (with the migration)" )
                    , ( boxHeading "Land dk-1", "Land dk-1" )
                    , ( boxHeading "Land dk-1 (with the migration)", "Land dk-1 (with the migration)" )
                    , ( boxHeading "Wait for dk-1  (with the migration)", "Wait for dk-1  (with the migration)" )
                    ]
              }
            , { name = "when the options are whole the suggestion is whole, and the why still reads short under it"
              , cards =
                    [ card "c1"
                        |> asks "Land dk-1 (with the migration)?"
                        |> offers [ "Land dk-1", "Land dk-1 (with the migration)" ]
                        |> suggests "Land dk-1 (with the migration)"
                        |> explains [ para "dk-1 (with the migration) is ready." ]
                    ]
              , open = []
              , want =
                    [ ( partOfCard "c1" "suggestion", "Suggested: Land dk-1 (with the migration) dk-1 is ready." )
                    ]
              }
            , { name = "a different bracket in the why leaves the suggestion and the options as written"
              , cards =
                    [ card "c1"
                        |> asks "Land dk-1 (with the migration)?"
                        |> suggests "Land dk-1 (with the migration)"
                        |> explains [ para "dk-1 (without the migration) broke the tests." ]
                        |> offers [ "Land dk-1 (with the migration)", "Land dk-1" ]
                    ]
              , open = []
              , want =
                    [ ( partOfCard "c1" "suggestion", "Suggested: Land dk-1 (with the migration) dk-1 (without the migration) broke the tests." )
                    , ( option "c1" 0, "Land dk-1 (with the migration) (suggested)" )
                    , ( option "c1" 1, "Land dk-1" )
                    ]
              }
            , { name = "a bare id in an option keeps a suggestion that is not that option as written"
              , cards =
                    [ card "c1"
                        |> asks "Land dk-1 (with the migration)?"
                        |> suggests "Land dk-1 (with the migration)"
                        |> offers [ "With the migration", "Land dk-1" ]
                    ]
              , open = []
              , want =
                    [ ( partOfCard "c1" "suggestion", "Suggested: Land dk-1 (with the migration)" )
                    , ( option "c1" 0, "With the migration (suggested)" )
                    , ( option "c1" 1, "Land dk-1" )
                    ]
              }
            , { name = "with nothing above, an earlier card whose other option names the id bare is as written"
              , cards =
                    [ card "c1"
                        |> follows "c0" "Which?" ""
                    ]
              , open = earlierOpened (earlier |> suggests "Land dk-1 (with the migration)" |> offers [ "Land dk-1 (with the migration)", "Land dk-1" ])
              , want =
                    [ ( partOfCard "c1" "follows-suggestion", "Suggested: Land dk-1 (with the migration)" )
                    , ( earlierOption 0, "Land dk-1 (with the migration)" )
                    , ( earlierOption 1, "Land dk-1" )
                    ]
              }
            , { name = "another bracket for the id in an option keeps every option as written"
              , cards =
                    [ card "c1"
                        |> asks "Land dk-1 (with the migration)?"
                        |> offers [ "Land dk-1 (with the migration)", "Land dk-1 (suggested)" ]
                    ]
              , open = []
              , want =
                    [ ( option "c1" 0, "Land dk-1 (with the migration) (suggested)" )
                    , ( option "c1" 1, "Land dk-1 (suggested)" )
                    ]
              }
            , { name = "with nothing above, a repeated option stays as written when others name the id bare or otherwise"
              , cards =
                    [ card "c1"
                        |> offers [ "Land dk-1 (with the migration)", "Land dk-1 (with the migration)", "Land dk-1", "Land dk-1 (B)" ]
                    ]
              , open = []
              , want =
                    [ ( option "c1" 0, "Land dk-1 (with the migration) (suggested)" )
                    , ( option "c1" 1, "Land dk-1 (with the migration)" )
                    , ( option "c1" 2, "Land dk-1" )
                    , ( option "c1" 3, "Land dk-1 (B)" )
                    ]
              }
            , { name = "with nothing above, a repeated option of an earlier card stays as written when another names the id bare"
              , cards =
                    [ card "c1"
                        |> follows "c0" "Which?" ""
                    ]
              , open = earlierOpened (earlier |> offers [ "Land dk-1 (with the migration)", "Land dk-1 (with the migration)", "Land dk-1" ])
              , want =
                    [ ( earlierOption 0, "Land dk-1 (with the migration)" )
                    , ( earlierOption 1, "Land dk-1 (with the migration)" )
                    , ( earlierOption 2, "Land dk-1" )
                    ]
              }
            , { name = "an option with an unpaired bracket counts as naming the id bare"
              , cards =
                    [ card "c1"
                        |> asks "Land dk-1 (with the migration)?"
                        |> offers [ "Land dk-1 (with the migration)", "Wait for dk-1 (with the migration) :(" ]
                    ]
              , open = []
              , want =
                    [ ( option "c1" 0, "Land dk-1 (with the migration) (suggested)" )
                    , ( option "c1" 1, "Wait for dk-1 (with the migration) :(" )
                    , ( boxHeading "Land dk-1 (with the migration)", "Land dk-1 (with the migration)" )
                    ]
              }
            , { name = "a bare id keeps the whole group as written, the option that names only another id too"
              , cards =
                    [ card "c1"
                        |> asks "Is dk-1 (A) before dk-2 (B)?"
                        |> offers [ "Land dk-1 (A)", "Land dk-1", "Land dk-2 (B)" ]
                    ]
              , open = []
              , want =
                    [ ( option "c1" 0, "Land dk-1 (A) (suggested)" )
                    , ( option "c1" 1, "Land dk-1" )
                    , ( option "c1" 2, "Land dk-2 (B)" )
                    ]
              }
            , { name = "a suggestion and an option with the same bracket both lose a title that stands above"
              , cards =
                    [ card "c1"
                        |> asks "Land dk-1 (with the migration)?"
                        |> suggests "Land dk-1 (with the migration)"
                        |> offers [ "Land dk-1 (with the migration)", "Wait" ]
                    ]
              , open = []
              , want =
                    [ ( partOfCard "c1" "suggestion", "Suggested: Land dk-1" )
                    , ( option "c1" 0, "Land dk-1 (suggested)" )
                    , ( option "c1" 1, "Wait" )
                    ]
              }
            , { name = "an id that is bare everywhere among them leaves another id's title short"
              , cards =
                    [ card "c1"
                        |> asks "Is dk-1 (A) before dk-2?"
                        |> suggests "Land dk-1 (A) after dk-2"
                        |> offers [ "Land dk-1 (A) after dk-2", "Wait for dk-2" ]
                    ]
              , open = []
              , want =
                    [ ( partOfCard "c1" "suggestion", "Suggested: Land dk-1 after dk-2" )
                    , ( option "c1" 0, "Land dk-1 after dk-2 (suggested)" )
                    ]
              }
            , { name = "a bare id in the suggestion of an opened earlier card keeps its option as written"
              , cards =
                    [ card "c1"
                        |> follows "c0" "Land dk-1 (with the migration)?" ""
                    ]
              , open = earlierOpened (earlier |> suggests "Land dk-1" |> offers [ "Land dk-1 (with the migration)", "Wait" ])
              , want =
                    [ ( earlierOption 0, "Land dk-1 (with the migration)" )
                    ]
              }
            , { name = "an option that would read as a file path without its bracket is as written"
              , cards =
                    [ card "c1"
                        |> asks "Land dk-1 (with the migration)?"
                        |> offers [ "Land dk-1 (with the migration)/notes.md", "Land dk-1/notes.md" ]
                    ]
              , open = []
              , want =
                    [ ( option "c1" 0, "Land dk-1 (with the migration)/notes.md (suggested)" )
                    ]
              }
            , { name = "details alone that disagree keep every title as written, and a body under one still reads short"
              , cards =
                    [ card "c1"
                        |> offers [ "Keep it", "Drop it" ]
                        |> detailed [ detail "Land dk-1 (with the migration)" [ para "x" ], detail "Land dk-1" [ para "x" ], detail "Test dk-1 (with the migration)" [ para "dk-1 (with the migration)" ] ]
                    ]
              , open = []
              , want =
                    [ ( detailTitle "c1" 0, "Land dk-1 (with the migration)" )
                    , ( detailTitle "c1" 1, "Land dk-1" )
                    , ( detailTitle "c1" 2, "Test dk-1 (with the migration)" )
                    , ( detailBody "c1" 2, "dk-1" )
                    ]
              }
            , { name = "a bare id in a detail's title alone keeps the suggestion, the option and its box heading as written"
              , cards =
                    [ card "c1"
                        |> asks "Land dk-1 (with the migration)?"
                        |> suggests "Land dk-1 (with the migration)"
                        |> offers [ "Land dk-1 (with the migration)", "Wait" ]
                        |> detailed [ detail "Cost of dk-1" [ para "x" ] ]
                    ]
              , open = []
              , want =
                    [ ( partOfCard "c1" "suggestion", "Suggested: Land dk-1 (with the migration)" )
                    , ( option "c1" 0, "Land dk-1 (with the migration) (suggested)" )
                    , ( boxHeading "Land dk-1 (with the migration)", "Land dk-1 (with the migration)" )
                    ]
              }
            , { name = "a title in an option's opened box is as written when another option's detail names the id bare"
              , cards =
                    [ card "c1"
                        |> asks "Land dk-1 (with the migration)?"
                        |> offers [ "Do it", "Wait" ]
                        |> detailed [ optionDetail "Do it" "dk-1 (with the migration) cost" [ para "x" ], optionDetail "Wait" "dk-1 cost" [ para "x" ] ]
                    ]
              , open = [ Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "Do it") ]
              , want =
                    [ ( optionBox "c1" >> Query.find [ class "detail-title" ], "dk-1 (with the migration) cost" )
                    ]
              }
            , { name = "a bare title under no option of an earlier card keeps its option and every other title as written"
              , cards =
                    [ card "c1"
                        |> follows "c0" "Land dk-1 (with the migration)?" ""
                    ]
              , open = earlierOpened (earlier |> offers [ "Land dk-1 (with the migration)", "Wait" ] |> detailed [ optionDetail "Wait" "dk-1 (with the migration) cost" [ para "x" ], detail "dk-1 (with the migration) today" [ para "x" ], detail "dk-1 later" [ para "x" ] ])
              , want =
                    [ ( earlierOption 0, "Land dk-1 (with the migration)" )
                    , ( earlierOption 1 >> Query.find [ class "detail-title" ], "dk-1 (with the migration) cost" )
                    , ( earlierDetail 0, "dk-1 (with the migration) today" )
                    ]
              }
            , { name = "a bare title under an option of an earlier card keeps the titles under no option as written"
              , cards =
                    [ card "c1"
                        |> follows "c0" "Land dk-1 (with the migration)?" ""
                    ]
              , open = earlierOpened (earlier |> offers [ "Land dk-1 (with the migration)", "Wait" ] |> detailed [ optionDetail "Wait" "dk-1 cost" [ para "x" ], detail "dk-1 (with the migration) today" [ para "x" ] ])
              , want =
                    [ ( earlierOption 0, "Land dk-1 (with the migration)" )
                    , ( earlierDetail 0, "dk-1 (with the migration) today" )
                    ]
              }
            , { name = "a bracket the question keeps for what follows it still counts for the suggestion"
              , cards =
                    [ card "c1"
                        |> asks "Land dk-1 (A).2 or dk-1 (A).2?"
                        |> suggests "Land dk-1 (A) now"
                    ]
              , open = []
              , want =
                    [ ( question "c1", "Land dk-1 (A).2 or dk-1 (A).2?" )
                    , ( partOfCard "c1" "suggestion", "Suggested: Land dk-1 now" )
                    ]
              }
            , { name = "a bare id in a detail's body alone leaves the suggestion and the title short"
              , cards =
                    [ card "c1"
                        |> asks "Land dk-1 (with the migration)?"
                        |> suggests "Land dk-1 (with the migration)"
                        |> detailed [ detail "Land dk-1 (with the migration)" [ para "dk-1 broke." ] ]
                    ]
              , open = []
              , want =
                    [ ( partOfCard "c1" "suggestion", "Suggested: Land dk-1" )
                    , ( detailTitle "c1" 0, "Land dk-1" )
                    ]
              }
            ]
        )


placesRead :
    { name : String
    , cards : List Snapshot.Card
    , open : List Page.Msg
    , want : List ( Page.Model -> Query.Single Page.Msg, String )
    }
    -> Test
placesRead row =
    test row.name <|
        \_ ->
            cardsPage row.cards
                |> apply row.open
                |> Expect.all (List.map (\( find, words ) -> find >> reads words) row.want)


{-| The heading of the box with an option's details, the box opened.
-}
boxHeading : String -> Page.Model -> Query.Single Page.Msg
boxHeading optionName =
    apply [ Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" optionName) ] >> optionBox "c1" >> Query.find [ tag "h3" ]


earlierOption : Int -> Page.Model -> Query.Single Page.Msg
earlierOption index =
    viewing >> Query.findAll [ dataPart "follows-option" ] >> Query.index index


{-| The title of an opened earlier card's detail that is under no option.
-}
earlierDetail : Int -> Page.Model -> Query.Single Page.Msg
earlierDetail index =
    viewing >> Query.findAll [ dataPart "follows-detail" ] >> Query.index index >> Query.find [ class "detail-title" ]


linkedBracket : Test
linkedBracket =
    describe "a bracket that holds a link"
        [ describe "is never left out"
            (List.map partReads
                [ { name = "a link in the bracket stays"
                  , cards = [ explainedUnderDiff [ Paragraph [ Text "dk-1 (", diffLink, Text ") is ready." ] ] ]
                  , open = []
                  , find = partOfCard "c1" "suggestion"
                  , want = "Suggested: Go dk-1 (see the diff) is ready."
                  }
                , { name = "a link with a bold label in the bracket stays"
                  , cards = [ explainedUnderDiff [ Paragraph [ Text "dk-1 (", Link Web "https://example.test/evidence" [ Strong [ Text "see the diff" ] ], Text ") is ready." ] ] ]
                  , open = []
                  , find = partOfCard "c1" "suggestion"
                  , want = "Suggested: Go dk-1 (see the diff) is ready."
                  }
                , { name = "a link with a label in inline code in the bracket stays"
                  , cards = [ explainedUnderDiff [ Paragraph [ Text "dk-1 (", Link Web "https://example.test/evidence" [ Code "see the diff" ], Text ") is ready." ] ] ]
                  , open = []
                  , find = partOfCard "c1" "suggestion"
                  , want = "Suggested: Go dk-1 (see the diff) is ready."
                  }
                ]
            )
        , bodyReads "Which?"
            { name = "counts for the text below it"
            , body =
                [ Paragraph [ Text "dk-1 (", Link Web "https://example.test" [ Text "Fix the fonts" ], Text ")." ]
                , para "dk-1 (Fix the fonts)."
                ]
            , want = "dk-1 (Fix the fonts).dk-1."
            }
        ]


diffLink : Inline
diffLink =
    Link Web "https://example.test/evidence" [ Text "see the diff" ]


explainedUnderDiff : RichText.Doc -> Snapshot.Card
explainedUnderDiff why =
    card "c1" |> asks "Land dk-1 (see the diff)?" |> suggests "Go" |> explains why


briefingSplit : Test
briefingSplit =
    describe "the first line of a briefing and the rest of its first paragraph are two texts"
        [ test "an id that ends the first line and a bracket that starts the next are no mention" <|
            \_ ->
                cardsPage [ card "c1" |> briefed [ lines [ "dk-1 (Fix the fonts) and dk-1", "(Fix the fonts) is built." ] ] ]
                    |> Expect.all
                        [ firstLine >> reads "dk-1 (Fix the fonts) and dk-1"
                        , rest >> reads "(Fix the fonts) is built."
                        ]
        , test "a bracket opened on the first line and closed on the next is unpaired in both, and neither counts" <|
            \_ ->
                cardsPage
                    [ card "c1"
                        |> briefed [ lines [ "dk-1 (Fix the fonts), dk-1 (Fix the fonts) (see", "below) dk-1 (Fix the fonts)." ] ]
                        |> asks "Land dk-1 (Fix the fonts)?"
                    ]
                    |> Expect.all
                        [ firstLine >> reads "dk-1 (Fix the fonts), dk-1 (Fix the fonts) (see"
                        , rest >> reads "below) dk-1 (Fix the fonts)."
                        , question "c1" >> reads "Land dk-1 (Fix the fonts)?"
                        ]
        , test "the briefing of an opened earlier card is not split at its first line" <|
            \_ ->
                cardsPage [ card "c1" |> follows "c0" "Which?" "" ]
                    |> apply (earlierOpened (earlier |> briefed [ lines [ "dk-1 (Fix the fonts) and dk-1", "(Fix the fonts)." ] ]))
                    |> partOfCard "c1" "follows-briefing"
                    |> reads "dk-1 (Fix the fonts) and dk-1."
        ]


markedUp : Test
markedUp =
    describe "a marked-up text follows the rule"
        [ describe "under a question that says the title"
            (List.map (bodyReads "Land dk-1 (Fix the fonts)?")
                [ { name = "a bold id and bracket", body = [ Paragraph [ Strong [ Text "dk-1 (Fix the fonts)" ], Text " is built" ] ], want = "dk-1 is built" }
                , { name = "a bracket after a bold id", body = [ Paragraph [ Strong [ Text "dk-1" ], Text " (Fix the fonts) is built" ] ], want = "dk-1 is built" }
                , { name = "a bracket after an id in inline code", body = [ Paragraph [ Code "dk-1", Text " (Fix the fonts) is built" ] ], want = "dk-1 is built" }
                , { name = "a title with code and bold words is compared by the words shown", body = [ Paragraph [ Text "dk-1 (Fix ", Code "the", Text " ", Strong [ Text "fonts" ], Text ") is built" ] ], want = "dk-1 is built" }
                , { name = "a bracket on the next line of a paragraph", body = [ lines [ "See dk-1", "(Fix the fonts)." ] ], want = "See dk-1." }
                , { name = "a bracket in inline code is not paired", body = [ Paragraph [ Code ":)", Text " dk-1 (Fix the fonts)" ] ], want = ":) dk-1" }
                , { name = "an opening bracket in inline code is not paired", body = [ Paragraph [ Code "f(", Text " dk-1 (Fix the fonts)" ] ], want = "f( dk-1" }
                , { name = "a bracket in a link's label is not paired", body = [ Paragraph [ Link Web "https://example.test" [ Text "a)" ], Text " dk-1 (Fix the fonts)" ] ], want = "a) dk-1" }
                , { name = "a mention in inline code is whole", body = [ Paragraph [ Code "dk-1 (Fix the fonts)" ] ], want = "dk-1 (Fix the fonts)" }
                , { name = "a mention in a code block is whole", body = [ codeBlock "dk-1 (Fix the fonts)" ], want = "dk-1 (Fix the fonts)" }
                , { name = "a mention in a markdown quote is whole", body = [ Quote [ para "dk-1 (Fix the fonts)" ] ], want = "dk-1 (Fix the fonts)" }
                , { name = "a mention in a link's label is whole", body = [ Paragraph [ Link Web "https://example.test" [ Text "dk-1 (Fix the fonts)" ] ] ], want = "dk-1 (Fix the fonts)" }
                , { name = "a path that the bracket ends keeps the paragraph whole", body = [ Paragraph [ Text "Open docs/", Strong [ Text "dk-1" ], Text " (Fix the fonts).md" ] ], want = "Open docs/dk-1 (Fix the fonts).md" }
                ]
            )
        , describe "with no title above it"
            (List.map (bodyReads "Which?")
                [ { name = "a markdown quote counts for nothing below it", body = [ Quote [ para "dk-1 (Fix the fonts)." ], para "dk-1 (Fix the fonts)." ], want = "dk-1 (Fix the fonts).dk-1 (Fix the fonts)." }
                , { name = "a code block counts for nothing below it", body = [ codeBlock "dk-1 (Fix the fonts).", para "dk-1 (Fix the fonts)." ], want = "dk-1 (Fix the fonts).dk-1 (Fix the fonts)." }
                , { name = "a link's label counts for nothing below it", body = [ Paragraph [ Link Web "https://example.test" [ Text "dk-1 (Fix the fonts)." ] ], para "dk-1 (Fix the fonts)." ], want = "dk-1 (Fix the fonts).dk-1 (Fix the fonts)." }
                , { name = "a mention in inline code counts for nothing below it", body = [ Paragraph [ Code "dk-1 (Fix the fonts)." ], para "dk-1 (Fix the fonts)." ], want = "dk-1 (Fix the fonts).dk-1 (Fix the fonts)." }
                , { name = "a paragraph with an unpaired bracket counts for nothing below it", body = [ para "dk-1 (Fix the fonts) :)", para "dk-1 (Fix the fonts)." ], want = "dk-1 (Fix the fonts) :)dk-1 (Fix the fonts)." }
                , { name = "a mention does not run from one paragraph into the next", body = [ para "dk-1 (Fix the fonts). See dk-1", para "(Fix the fonts)." ], want = "dk-1 (Fix the fonts). See dk-1(Fix the fonts)." }
                , { name = "a heading comes before the paragraph under it", body = [ Heading 2 [ Text "dk-1 (Fix the fonts)" ], para "dk-1 (Fix the fonts)." ], want = "dk-1 (Fix the fonts)dk-1." }
                , { name = "list items are read in order", body = [ bullets [ "dk-1 (Fix the fonts),", "then dk-1 (Fix the fonts)." ] ], want = "dk-1 (Fix the fonts),then dk-1." }
                , { name = "table cells are read row by row, the head first"
                  , body =
                        [ Table
                            { align = [ AlignNone, AlignNone ]
                            , head = [ [ Text "dk-2 (B)" ], [ Text "Then" ] ]
                            , rows =
                                [ [ [ Text "dk-2 (B)" ], [ Text "dk-1 (A)" ] ]
                                , [ [ Text "dk-1 (A)" ], [ Text "end" ] ]
                                ]
                            }
                        ]
                  , want = "dk-2 (B)Thendk-2dk-1 (A)dk-1end"
                  }
                ]
            )
        , test "what is left of a bold id stays bold and a link" <|
            \_ ->
                underTitle [ Paragraph [ Strong [ Text "dk-1 (Fix the fonts)" ], Text " is built" ] ]
                    |> detailBody "c1" 0
                    |> Query.find [ tag "strong" ]
                    |> Expect.all
                        [ reads "dk-1"
                        , Query.has [ dataPart "bead-link" ]
                        ]
        , test "what is left of an id in inline code stays code" <|
            \_ ->
                underTitle [ Paragraph [ Code "dk-1", Text " (Fix the fonts) is built" ] ]
                    |> detailBody "c1" 0
                    |> Query.find [ tag "code" ]
                    |> reads "dk-1"
        , test "a briefing that starts with a markdown quote keeps its first line whole, and it counts for nothing" <|
            \_ ->
                cardsPage
                    [ card "c1"
                        |> briefed [ Quote [ para "dk-1 (Fix the fonts) and dk-1 (Fix the fonts)" ] ]
                        |> asks "Land dk-1 (Fix the fonts)?"
                    ]
                    |> Expect.all
                        [ firstLine >> reads "dk-1 (Fix the fonts) and dk-1 (Fix the fonts)"
                        , question "c1" >> reads "Land dk-1 (Fix the fonts)?"
                        ]
        , test "a bold bracket that is left out leaves no empty bold behind" <|
            \_ ->
                underTitle [ Paragraph [ Text "dk-1 (", Strong [ Text "Fix the fonts" ], Text ") is built" ] ]
                    |> detailBody "c1" 0
                    |> Expect.all
                        [ reads "dk-1 is built"
                        , Query.findAll [ tag "strong" ] >> Query.count (Expect.equal 0)
                        ]
        , test "a briefing whose first list item is a markdown quote counts for nothing in the question" <|
            \_ ->
                cardsPage
                    [ card "c1"
                        |> briefed [ ListBlock { ordered = False, start = 0, items = [ { task = Nothing, blocks = [ Quote [ para "dk-1 (Fix the fonts)" ] ] } ] } ]
                        |> asks "Land dk-1 (Fix the fonts)?"
                    ]
                    |> question "c1"
                    |> reads "Land dk-1 (Fix the fonts)?"
        ]


underTitle : RichText.Doc -> Page.Model
underTitle body =
    cardsPage [ card "c1" |> asks "Land dk-1 (Fix the fonts)?" |> detailed [ detail "Today" body ] ]


bodyReads : String -> { name : String, body : RichText.Doc, want : String } -> Test
bodyReads asked row =
    test row.name <|
        \_ ->
            cardsPage [ card "c1" |> asks asked |> detailed [ detail "Today" row.body ] ]
                |> detailBody "c1" 0
                |> reads row.want


keptWhole : Test
keptWhole =
    test "a question whose brackets do not pair up is whole and counts for nothing in the why" <|
        \_ ->
            cardsPage
                [ card "c1"
                    |> asks "dk-1 (Fix the fonts) :)"
                    |> suggests "Go"
                    |> explains [ para "dk-1 (Fix the fonts)" ]
                ]
                |> Expect.all
                    [ question "c1" >> reads "dk-1 (Fix the fonts) :)"
                    , partOfCard "c1" "suggestion" >> reads "Suggested: Go dk-1 (Fix the fonts)"
                    ]


suggestedMark : Test
suggestedMark =
    describe "the (suggested) docket adds to the first option is never a title"
        (List.map partReads
            [ { name = "it stays after an id that stood above with the same words"
              , cards = [ card "c1" |> asks "Is dk-1 (suggested) right?" |> offers [ "dk-1" ] ]
              , open = []
              , find = option "c1" 0
              , want = "dk-1 (suggested)"
              }
            , { name = "it does not count for a text below"
              , cards = [ card "c1" |> offers [ "dk-1" ] |> detailed [ detail "Today" [ para "dk-1 (suggested) why" ] ] ]
              , open = []
              , find = detailBody "c1" 0
              , want = "dk-1 (suggested) why"
              }
            ]
        )


sentWhole : Test
sentWhole =
    describe "what the page sends and looks things up by stays the whole text"
        [ test "a picked option is sent whole and reads short with its marks" <|
            \_ ->
                let
                    opening : Page.Model
                    opening =
                        cardsPage
                            [ card "c1"
                                |> asks "Which first, dk-1 (Fix the fonts)?"
                                |> offers [ "dk-1 (Fix the fonts)", "Neither" ]
                            ]

                    pick : Page.Msg
                    pick =
                        Page.ThreadsMsg (Threads.AnswerPressed "c1" "dk-1 (Fix the fonts)")
                in
                opening
                    |> Expect.all
                        [ option "c1" 0 >> reads "dk-1 (suggested)"
                        , option "c1" 0 >> Event.simulate Event.click >> Event.expect pick
                        , \m -> Main.requestsFor m pick |> Expect.equal [ Requests.answerRequest "page-1" "page-1:1" "c1" "dk-1 (Fix the fonts)" ]

                        -- The focus stays on the card, so the option now starts
                        -- with its key, a.
                        , apply [ pick ] >> option "c1" 0 >> reads "adk-1 (suggested) ✓"
                        ]
        , test "a shortened detail is opened under its whole title" <|
            \_ ->
                cardsPage [ card "c1" |> asks "Land dk-1 (Fix the fonts)?" |> detailed [ detail "dk-1 (Fix the fonts) today" [ para "x" ] ] ]
                    |> Expect.all
                        [ detailTitle "c1" 0 >> reads "dk-1 today"
                        , viewing
                            >> Query.find [ id "detail-c1-0" ]
                            >> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool True ) ] ) ]))
                            >> Event.expect (Page.ThreadsMsg (Threads.DetailToggled "c1" "dk-1 (Fix the fonts) today" True))
                        ]
        , test "the earlier card's option that was the answer is marked though it reads short" <|
            \_ ->
                cardsPage [ card "c1" |> follows "c0" "Which?" "dk-1 (Fix the fonts)" ]
                    |> apply (earlierOpened (earlier |> briefed [ para "dk-1 (Fix the fonts)" ] |> offers [ "dk-1 (Fix the fonts)" ]))
                    |> partOfCard "c1" "follows-option"
                    |> Expect.all
                        [ reads "dk-1"
                        , Query.has [ attribute (Html.Attributes.attribute "data-state" "answer") ]
                        ]
        , test "a shortened option of a focused card keeps the key to its details" <|
            \_ ->
                cardsPage
                    [ card "c1"
                        |> asks "Ship dk-1 (Fix the fonts)?"
                        |> offers [ "Land dk-1 (Fix the fonts)" ]
                        |> detailed [ optionDetail "Land dk-1 (Fix the fonts)" "Cost" [ para "x" ] ]
                    ]
                    |> apply [ Page.ThreadsMsg (Threads.CardFocused "c1") ]
                    |> option "c1" 0
                    |> reads "aS-aLand dk-1 (suggested)"
        ]


openingParts : Test
openingParts =
    describe "opening or folding a part changes no word outside it"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        cardsPage
                            [ card "c1"
                                |> briefed [ para "Built.", para "dk-1 (Fix the fonts) passed." ]
                                |> follows "c0" "Which?" ""
                                |> asks "Ship dk-1 (Fix the fonts)?"
                                |> offers [ "Do it" ]
                                |> detailed
                                    [ detail "Today" [ para "dk-2 (Add a key)." ]
                                    , optionDetail "Do it" "Cost" [ para "dk-2 (Add a key)." ]
                                    , detail "dk-2 (Add a key) later" [ para "x" ]
                                    ]
                            ]
                            |> apply row.steps
                            |> row.find
                            |> reads row.want
            )
            [ { name = "the rest of the briefing opened"
              , steps = [ Page.ThreadsMsg (Threads.BriefingToggled "s1" "review" True) ]
              , find = question "c1"
              , want = "Ship dk-1 (Fix the fonts)?"
              }
            , { name = "a detail opened"
              , steps = [ Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True) ]
              , find = detailTitle "c1" 2
              , want = "dk-2 (Add a key) later"
              }
            , { name = "an option's details opened"
              , steps = [ Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "Do it") ]
              , find = detailTitle "c1" 2
              , want = "dk-2 (Add a key) later"
              }
            , { name = "the earlier card opened"
              , steps = earlierOpened (earlier |> briefed [ para "dk-1 (Fix the fonts) was planned." ])
              , find = question "c1"
              , want = "Ship dk-1 (Fix the fonts)?"
              }
            ]
        )


ownersWords : Test
ownersWords =
    describe "the owner's words are whole"
        (List.map partReads
            [ { name = "a typed answer"
              , cards = [ answered "dk-1 (Fix the fonts)" (card "c1" |> asks "Land dk-1 (Fix the fonts)?" |> offers [ "Yes" ]) ]
              , open = []
              , find = viewing >> Query.find [ id "card-c1" ] >> Query.find [ class "typed-answer" ]
              , want = "Typed dk-1 (Fix the fonts) ✓"
              }
            , { name = "the earlier answer in the quote"
              , cards = [ card "c1" |> follows "" "Is dk-1 (Fix the fonts) done?" "dk-1 (Fix the fonts)" ]
              , open = []
              , find = partOfCard "c1" "follows-answer"
              , want = "dk-1 (Fix the fonts)"
              }
            ]
        )


otherStates : Test
otherStates =
    describe "a card that is not open reads as it does while open"
        (List.map partReads
            [ { name = "a set-aside card's question"
              , cards = [ parked (card "c1" |> briefed [ para "dk-1 (Fix the fonts) is built." ] |> asks "Land dk-1 (Fix the fonts)?") ]
              , open = []
              , find = question "c1"
              , want = "Land dk-1?"
              }
            , { name = "an answered card's question"
              , cards = [ answered "Yes" (card "c1" |> briefed [ para "dk-1 (Fix the fonts) is built." ] |> asks "Land dk-1 (Fix the fonts)?") ]
              , open = []
              , find = question "c1"
              , want = "Land dk-1?"
              }
            , { name = "an answered card's suggestion"
              , cards = [ answered "Yes" (card "c1" |> asks "Land dk-1 (Fix the fonts)?" |> suggests "Land dk-1 (Fix the fonts)") ]
              , open = []
              , find = partOfCard "c1" "suggestion"
              , want = "Suggested: Land dk-1"
              }
            ]
        )


savedReport : Test
savedReport =
    test "a page saved before this story still opens, and follows the rule" <|
        \_ ->
            case Decode.decodeString Page.modelDecoder pageSavedBefore of
                Ok saved ->
                    saved
                        |> question "c1"
                        |> reads "Is dk-1 (Fix the fonts) fixed by dk-1?"

                Err error ->
                    Expect.fail (Decode.errorToString error)


pageSavedBefore : String
pageSavedBefore =
    """{"page":"page-1","board":{"seq":1,"home":"","prefixes":["dk"],"sessions":[{"session":"s1","project":"/work/p","cards":[{"id":"c1","source":"review","briefing":"","briefingDoc":[],"question":"Is dk-1 (Fix the fonts) fixed by dk-1 (Fix the fonts)?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"It is free on every machine."}]}],"details":[],"status":"open","answer":"","kind":""}]}],"units":[],"running":[]},"typed":{},"open":[],"optionDetails":{},"focused":null,"typing":null,"bead":null,"file":null,"scrollPending":false,"keyList":false,"layout":[{"project":"/work/p","stacks":[{"session":"s1","groups":[{"source":"review","ids":["c1"]}]}]}]}"""



-- The page


cardsPage : List Snapshot.Card -> Page.Model
cardsPage cards =
    let
        board : Snapshot.Snapshot
        board =
            Fixtures.board
    in
    update
        (TestPage.boardLoaded { board | prefixes = [ "bs", "dk" ], sessions = [ Fixtures.session cards ] })
        TestPage.fresh


titled : String -> String -> Page.Msg
titled beadId title =
    Page.BeadTitlesMsg (BeadTitles.BeadTitled beadId (Ok (bead beadId title)))


bead : String -> String -> Bead
bead beadId title =
    { id = beadId
    , title = title
    , status = "open"
    , description = Nothing
    , design = Nothing
    , acceptanceCriteria = Nothing
    , notes = Nothing
    , labels = []
    }


{-| The steps that open the earlier card of c1's quote.
-}
earlierOpened : Snapshot.Card -> List Page.Msg
earlierOpened shown =
    [ Page.ThreadsMsg (Threads.EarlierPressed "c1" "c0"), Page.ThreadsMsg (Threads.EarlierLoaded "c1" (Ok shown)) ]


mouseenter : ( String, Encode.Value )
mouseenter =
    Event.custom "mouseenter"
        (Encode.object
            [ ( "target"
              , Encode.object
                    [ ( "offsetLeft", Encode.float 10 )
                    , ( "offsetTop", Encode.float 20 )
                    , ( "offsetHeight", Encode.float 16 )
                    ]
              )
            ]
        )



-- Cards


card : String -> Snapshot.Card
card cardId =
    let
        base : Snapshot.Card
        base =
            Fixtures.card
    in
    { base
        | id = cardId
        , source = "review"
        , briefing = ""
        , briefingDoc = []
        , question = "Which?"
        , options = []
        , recommendation = ""
        , why = ""
        , whyDoc = []
    }


earlier : Snapshot.Card
earlier =
    let
        base : Snapshot.Card
        base =
            card "c0"
    in
    { base | status = Sent }


from : String -> Snapshot.Card -> Snapshot.Card
from source shown =
    { shown | source = source }


briefed : RichText.Doc -> Snapshot.Card -> Snapshot.Card
briefed doc shown =
    { shown | briefingDoc = doc }


asks : String -> Snapshot.Card -> Snapshot.Card
asks asked shown =
    { shown | question = asked }


follows : String -> String -> String -> Snapshot.Card -> Snapshot.Card
follows earlierId asked answer shown =
    { shown | follows = Just { card = earlierId, question = asked, answer = answer } }


suggests : String -> Snapshot.Card -> Snapshot.Card
suggests recommendation shown =
    { shown | recommendation = recommendation }


explains : RichText.Doc -> Snapshot.Card -> Snapshot.Card
explains doc shown =
    { shown | whyDoc = doc }


offers : List String -> Snapshot.Card -> Snapshot.Card
offers options shown =
    { shown | options = options }


detailed : List Snapshot.Detail -> Snapshot.Card -> Snapshot.Card
detailed details shown =
    { shown | details = details }


answered : String -> Snapshot.Card -> Snapshot.Card
answered answer shown =
    { shown | status = Answered, answer = answer }


parked : Snapshot.Card -> Snapshot.Card
parked shown =
    { shown | status = Later }


detail : String -> RichText.Doc -> Snapshot.Detail
detail title body =
    { emptyDetail | title = title, body = "", bodyDoc = body }


optionDetail : String -> String -> RichText.Doc -> Snapshot.Detail
optionDetail optionName title body =
    { emptyDetail | title = title, body = "", bodyDoc = body, option = Just optionName }


para : String -> Block
para words =
    Paragraph [ Text words ]


{-| One paragraph with a line break between these lines.
-}
lines : List String -> Block
lines words =
    Paragraph (List.intersperse Break (List.map Text words))


codeBlock : String -> Block
codeBlock words =
    CodeBlock { language = "", tokens = [ { class = "", text = words } ] }


bullets : List String -> Block
bullets items =
    ListBlock { ordered = False, start = 0, items = List.map (\words -> { task = Nothing, blocks = [ para words ] }) items }



-- Elements of the page


partOfCard : String -> String -> Page.Model -> Query.Single Page.Msg
partOfCard cardId name =
    viewing >> Query.find [ id ("card-" ++ cardId) ] >> Query.find [ dataPart name ]


question : String -> Page.Model -> Query.Single Page.Msg
question cardId =
    partOfCard cardId "question"


sourceName : Page.Model -> Query.Single Page.Msg
sourceName =
    viewing >> Query.find [ dataPart "source-name" ]


firstLine : Page.Model -> Query.Single Page.Msg
firstLine =
    viewing >> Query.find [ dataPart "first-line" ]


rest : Page.Model -> Query.Single Page.Msg
rest =
    viewing >> Query.find [ dataPart "briefing" ] >> Query.find [ dataPart "rest" ]


option : String -> Int -> Page.Model -> Query.Single Page.Msg
option cardId index =
    viewing >> Query.find [ id ("option-" ++ cardId ++ "-" ++ String.fromInt index) ]


optionBox : String -> Page.Model -> Query.Single Page.Msg
optionBox cardId =
    viewing >> Query.find [ id ("option-details-" ++ cardId) ]


detailTitle : String -> Int -> Page.Model -> Query.Single Page.Msg
detailTitle cardId index =
    viewing >> Query.find [ id ("detail-" ++ cardId ++ "-" ++ String.fromInt index) ] >> Query.find [ tag "summary" ]


detailBody : String -> Int -> Page.Model -> Query.Single Page.Msg
detailBody cardId index =
    viewing >> Query.find [ id ("detail-" ++ cardId ++ "-" ++ String.fromInt index) ] >> Query.find [ dataPart "rich-text" ]



-- Reading what an element reads


{-| The whole text of an element, however it is split into text nodes, with a
line break for each br. The element must come from a find.
-}
reads : String -> Query.Single msg -> Expect.Expectation
reads want element =
    textOf element |> Expect.equal want


{-| elm-test hands out no element's text, so this reads it off the element as a
failing query prints it: a line for each tag and each text node, indented by
four spaces a level. A query that fails to find its element gives the failure
itself.
-}
textOf : Query.Single msg -> String
textOf element =
    let
        report : String
        report =
            element
                |> Query.has [ text "\u{0001}" ]
                |> Test.Runner.getFailureReason
                |> Maybe.map .description
                |> Maybe.withDefault ""
    in
    case String.split "\n\n\n▼ Query.has" report of
        [ before, _ ] ->
            before
                |> String.split "    1)  "
                |> List.reverse
                |> List.head
                |> Maybe.map (String.split "\n" >> List.drop 1 >> List.map (String.dropLeft 8) >> textLines 1 [])
                |> Maybe.withDefault report

        _ ->
            report


textLines : Int -> List String -> List String -> String
textLines depth found remaining =
    case remaining of
        [] ->
            String.concat (List.reverse found)

        line :: following ->
            if String.dropLeft (4 * (depth - 1)) line |> String.startsWith "</" then
                textLines (depth - 1) found following

            else if String.startsWith (String.repeat (4 * depth) " ") line then
                readLine depth found (String.dropLeft (4 * depth) line) following

            else
                -- The later lines of a text node that holds line breaks are
                -- not indented.
                textLines depth (("\n" ++ line) :: found) following


{-| A line that closes no tag: a tag that opens, or the words of a text node.
-}
readLine : Int -> List String -> String -> List String -> String
readLine depth found content following =
    if not (isOpenTag content) then
        textLines depth (content :: found) following

    else if String.startsWith "<br" content then
        textLines depth ("\n" :: found) following

    else if List.any (\void -> String.startsWith void content) [ "<input", "<hr", "<img" ] then
        textLines depth found following

    else
        textLines (depth + 1) found following


isOpenTag : String -> Bool
isOpenTag content =
    String.startsWith "<" content
        && (content |> String.dropLeft 1 |> String.left 1 |> String.all Char.isAlpha)
        && String.endsWith ">" content
