package example;

import java.nio.charset.StandardCharsets;
import java.nio.file.Path;

public class Main {
    public static void main(String[] args) throws Exception {
        for (int i = 0; i < args.length; i++) {
            System.out.printf("arg[%d]=<%s>%n", i, args[i]);
        }
        System.out.println("mode=" + System.getProperty("mode"));
        System.out.println("APP_ENV=" + System.getenv("APP_ENV"));
        System.out.println("cwd=" + Path.of("").toRealPath());
        try (var stream = Main.class.getResourceAsStream("/message.txt")) {
            System.out.println("resource=" + new String(stream.readAllBytes(), StandardCharsets.UTF_8).trim());
        }
    }
}
