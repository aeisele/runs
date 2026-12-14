@file:JvmName("EntryPoint")
package demo

fun main(args: Array<String>) {
    println("Kotlin " + args.single() + " on Java " + Runtime.version().feature())
}
