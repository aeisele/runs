# Load with eval "$(runs completion bash)" (also works on Bash 3.2).
_runs() {
    local -a words=()
    local i word candidate quoted trim='' quote=''
    COMPREPLY=()
    for ((i=1; i<=COMP_CWORD; i++)); do
        word=${COMP_WORDS[i]}
        [[ $word == -- && $i -lt $COMP_CWORD ]] && return 0
        # A colon is a word break in Bash. Rejoin the ID for matching but
        # only replace the part to the right of the colon in Readline.
        if [[ $word == intellij && ${COMP_WORDS[i+1]} == : ]]; then
            ((i+=1))
            word+=:
            if ((i < COMP_CWORD)); then
                ((i+=1))
                word+=${COMP_WORDS[i]}
            fi
        fi
        # Bash 3.2 keeps the colon in COMP_WORDS even when Readline
        # treats it as a word break. Only strip an unquoted prefix.
        if ((i == COMP_CWORD)) && [[ $COMP_WORDBREAKS == *:* && $word == intellij:* ]]; then
            trim=intellij:
        fi
        # Never eval text supplied by a project or by the command line.
        quote=''
        case $word in
            \'*) quote="'"; word=${word#\'}; word=${word%\'} ;;
            \"*) quote='"'; word=${word#\"}; word=${word%\"} ;;
            *) word=${word//\\ / } ;;
        esac
        words+=("$word")
    done
    local -a generate=(command runs __complete "${words[@]}")
    case ${COMP_WORDS[COMP_CWORD-1]} in
        --root|--java-home)
            if type compopt >/dev/null 2>&1; then
                compopt -o dirnames
                return 0
            fi
            generate=(compgen -d -- "$word") ;;
    esac
    while IFS= read -r candidate; do
        candidate=${candidate#"$trim"}
        case $quote in
            "'") quoted=${candidate//\'/\'\\\'\'} ;;
            '"')
                quoted=${candidate//\\/\\\\}
                quoted=${quoted//\"/\\\"}
                quoted=${quoted//\$/\\\$}
                quoted=${quoted//\`/\\\`}
                quoted=${quoted//\!/\"\\\!\"}
                ;;
            *) printf -v quoted '%q' "$candidate" ;;
        esac
        # Readline assumes a trailing quote closes the user's opening
        # quote, even when it is escaped or reopens the quoted portion.
        if [[ -n $quote && $quoted == *"$quote" ]]; then quoted+=$quote; fi
        COMPREPLY+=("$quoted")
    done < <("${generate[@]}")
}
complete -F _runs runs
