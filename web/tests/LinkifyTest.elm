module LinkifyTest exposing (suite)

import Expect
import Linkify exposing (Segment(..))
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "Linkify.split"
        [ describe "finding ids"
            (List.map splits
                [ ( "an id in a sentence", ( [ "sh", "bl" ], "Does sh-12 need the flag" ), [ Plain "Does ", BeadId "sh-12", Plain " need the flag" ] )
                , ( "an id of another known prefix with a dotted tail", ( [ "sh", "bl" ], "from bl-3.1 here" ), [ Plain "from ", BeadId "bl-3.1", Plain " here" ] )
                , ( "a text that is only an id", ( [ "sh" ], "sh-12" ), [ BeadId "sh-12" ] )
                , ( "two ids side by side", ( [ "sh", "bl" ], "sh-12 bl-3.1" ), [ BeadId "sh-12", Plain " ", BeadId "bl-3.1" ] )
                , ( "the same id twice", ( [ "sh" ], "sh-1 and sh-1" ), [ BeadId "sh-1", Plain " and ", BeadId "sh-1" ] )
                , ( "letters in the id", ( [ "sh" ], "see sh-abc now" ), [ Plain "see ", BeadId "sh-abc", Plain " now" ] )
                , ( "letters and digits mixed in the id", ( [ "sh" ], "see sh-a1b2 now" ), [ Plain "see ", BeadId "sh-a1b2", Plain " now" ] )
                , ( "digits then letters", ( [ "sh" ], "see sh-12a now" ), [ Plain "see ", BeadId "sh-12a", Plain " now" ] )
                , ( "several dotted parts", ( [ "sh" ], "sh-1.2.3 done" ), [ BeadId "sh-1.2.3", Plain " done" ] )
                , ( "a prefix of a project with a hyphenated tail like dk-5lb.22", ( [ "dk" ], "story dk-5lb.22 next" ), [ Plain "story ", BeadId "dk-5lb.22", Plain " next" ] )
                , ( "the longer of two prefixes that end alike", ( [ "sh", "ssh" ], "ssh-1 and sh-2" ), [ BeadId "ssh-1", Plain " and ", BeadId "sh-2" ] )
                , ( "an id at the start of a second line", ( [ "sh" ], "first\nsh-12\nlast" ), [ Plain "first\n", BeadId "sh-12", Plain "\nlast" ] )
                ]
            )
        , describe "bounds"
            (List.map splits
                [ ( "a trailing dot after the id stays outside", ( [ "bl" ], "bl-3.1." ), [ BeadId "bl-3.1", Plain "." ] )
                , ( "a trailing dot at the end of a sentence stays outside", ( [ "sh" ], "Is it sh-12. Yes" ), [ Plain "Is it ", BeadId "sh-12", Plain ". Yes" ] )
                , ( "a comma ends it", ( [ "sh" ], "sh-12, then" ), [ BeadId "sh-12", Plain ", then" ] )
                , ( "a question mark ends it", ( [ "sh" ], "is it sh-12?" ), [ Plain "is it ", BeadId "sh-12", Plain "?" ] )
                , ( "a colon ends it", ( [ "sh" ], "sh-12: done" ), [ BeadId "sh-12", Plain ": done" ] )
                , ( "parentheses bound it", ( [ "sh" ], "(sh-12)" ), [ Plain "(", BeadId "sh-12", Plain ")" ] )
                , ( "quotes bound it", ( [ "sh" ], "\"sh-12\"" ), [ Plain "\"", BeadId "sh-12", Plain "\"" ] )
                , ( "an underscore is not part of an id", ( [ "sh" ], "_sh-12_" ), [ Plain "_", BeadId "sh-12", Plain "_" ] )
                , ( "a dot followed by a letter is not part of the tail", ( [ "sh" ], "sh-12.a" ), [ BeadId "sh-12", Plain ".a" ] )
                , ( "a second dot with no digit after it is not part of the tail", ( [ "sh" ], "sh-12..3" ), [ BeadId "sh-12", Plain "..3" ] )
                ]
            )
        , describe "plain text"
            (List.map splits
                [ ( "no text", ( [ "sh" ], "" ), [] )
                , ( "no known prefixes", ( [], "sh-12" ), [ Plain "sh-12" ] )
                , ( "an unknown prefix", ( [ "sh", "bl" ], "does x-12 cover it" ), [ Plain "does x-12 cover it" ] )
                , ( "a known prefix glued to letters before it", ( [ "sh" ], "xsh-12" ), [ Plain "xsh-12" ] )
                , ( "a known prefix glued to a digit before it", ( [ "sh" ], "1sh-12" ), [ Plain "1sh-12" ] )
                , ( "a known prefix after a hyphen", ( [ "sh" ], "x-sh-12" ), [ Plain "x-sh-12" ] )
                , ( "an id followed by a hyphen and more", ( [ "sh" ], "sh-12-a" ), [ Plain "sh-12-a" ] )
                , ( "an id followed by a bare hyphen", ( [ "sh" ], "sh-12-" ), [ Plain "sh-12-" ] )
                , ( "a prefix and hyphen with nothing after", ( [ "sh" ], "sh-" ), [ Plain "sh-" ] )
                , ( "a prefix and hyphen then a space", ( [ "sh" ], "sh- 12" ), [ Plain "sh- 12" ] )
                , ( "a prefix and hyphen then a dot", ( [ "sh" ], "sh-.1" ), [ Plain "sh-.1" ] )
                , ( "the prefix alone", ( [ "sh" ], "the sh team" ), [ Plain "the sh team" ] )
                , ( "a prefix without its hyphen", ( [ "sh" ], "sh12" ), [ Plain "sh12" ] )
                ]
            )
        , test "an unknown id beside a known one leaves only the known one a link" <|
            \_ ->
                Linkify.split [ "sh", "bl" ] "Does sh-12 need the flag from bl-3.1, or does x-12 cover it?"
                    |> Expect.equal
                        [ Plain "Does "
                        , BeadId "sh-12"
                        , Plain " need the flag from "
                        , BeadId "bl-3.1"
                        , Plain ", or does x-12 cover it?"
                        ]
        ]


splits : ( String, ( List String, String ), List Segment ) -> Test
splits ( name, ( prefixes, text ), want ) =
    test name <|
        \_ -> Linkify.split prefixes text |> Expect.equal want
